package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	reEburLUFS = regexp.MustCompile(`Integrated loudness:\s*\r?\n\s*I:\s*([-\d.]+)\s*LUFS`)
	reEburTP   = regexp.MustCompile(`True peak:\s*\r?\n\s*Peak:\s*([-\d.]+)\s*dBFS`)
)

type qcMetrics struct {
	Bytes        int64
	SHA256       string
	Rev          string
	DurationMS   int
	LUFS         float64
	TruePeakDBTP float64
}

type probeInfo struct {
	CodecName   string
	SampleRate  int
	Channels    int
	DurationSec float64
	DurationMS  int
}

func normalizeAndQC(ctx context.Context, srcWAVPath, dstMP3Path string) (qcMetrics, error) {
	td, err := os.MkdirTemp("", "gen-open-audio-qc-")
	if err != nil {
		return qcMetrics{}, fmt.Errorf("create qc temp dir: %w", err)
	}
	defer os.RemoveAll(td)

	trimmedWAV := filepath.Join(td, "trimmed.wav")
	trimFilter := "silenceremove=start_periods=1:start_silence=0.02:start_threshold=-50dB,areverse,silenceremove=start_periods=1:start_silence=0.02:start_threshold=-50dB,areverse"
	if err := runCmd(ctx, "ffmpeg",
		"-y", "-v", "error",
		"-i", srcWAVPath,
		"-ac", "1", "-ar", strconv.Itoa(audioSampleRate),
		"-af", trimFilter,
		trimmedWAV,
	); err != nil {
		return qcMetrics{}, fmt.Errorf("ffmpeg trim silence: %w", err)
	}

	trimmedProbe, err := probeAudio(ctx, trimmedWAV)
	if err != nil {
		return qcMetrics{}, fmt.Errorf("ffprobe trimmed audio: %w", err)
	}
	if trimmedProbe.DurationSec <= minTrimDurSec {
		return qcMetrics{}, fmt.Errorf("trimmed clip too short or empty (%.3fs <= %.2fs)", trimmedProbe.DurationSec, minTrimDurSec)
	}

	inLUFS, _, err := measurePaddedEbur128(ctx, trimmedWAV)
	if err != nil {
		return qcMetrics{}, fmt.Errorf("measure input loudness: %w", err)
	}
	if inLUFS <= -69.9 {
		return qcMetrics{}, fmt.Errorf("input clip measured silence sentinel (%.2f LUFS)", inLUFS)
	}

	gainDB := clampFloat(targetLUFS-inLUFS, -24.0, 24.0)
	limitLin := math.Pow(10, limiterCeilingDB/20.0)

	var lastLUFS, lastTP float64
	for attempt := 0; attempt < 6; attempt++ {
		tmpMP3 := filepath.Join(td, fmt.Sprintf("out-%d.mp3", attempt))
		afRender := fmt.Sprintf(
			"volume=%.3fdB,alimiter=limit=%.5f:attack=3:release=10:level=disabled,adelay=50|50,apad=pad_dur=0.1,asetnsamples=n=576:p=1",
			gainDB, limitLin,
		)
		if err := runCmd(ctx, "ffmpeg",
			"-y", "-v", "error",
			"-i", trimmedWAV,
			"-af", afRender,
			"-map_metadata", "-1",
			"-codec:a", "libmp3lame",
			"-b:a", audioBitrate,
			"-ac", strconv.Itoa(audioChannels),
			"-ar", strconv.Itoa(audioSampleRate),
			tmpMP3,
		); err != nil {
			return qcMetrics{}, fmt.Errorf("ffmpeg encode attempt %d: %w", attempt+1, err)
		}

		outLUFS, outTP, err := measurePaddedEbur128(ctx, tmpMP3)
		if err != nil {
			return qcMetrics{}, fmt.Errorf("measure output loudness: %w", err)
		}
		lastLUFS, lastTP = outLUFS, outTP

		outProbe, err := probeAudio(ctx, tmpMP3)
		if err != nil {
			return qcMetrics{}, fmt.Errorf("ffprobe output mp3: %w", err)
		}
		if err := validateMP3Format(outProbe); err != nil {
			return qcMetrics{}, err
		}

		if outLUFS > -69.9 && outLUFS >= targetLUFS-lufsToleranceDB && outLUFS <= targetLUFS+lufsToleranceDB && outTP <= targetTPDB {
			mp3Bytes, err := os.ReadFile(tmpMP3)
			if err != nil {
				return qcMetrics{}, fmt.Errorf("read qc mp3: %w", err)
			}
			if len(mp3Bytes) < minMP3Bytes {
				return qcMetrics{}, fmt.Errorf("encoded mp3 too small (%d bytes < %d)", len(mp3Bytes), minMP3Bytes)
			}
			sum := sha256.Sum256(mp3Bytes)
			shaHex := hex.EncodeToString(sum[:])
			if err := atomicWriteFile(dstMP3Path, mp3Bytes, 0o644); err != nil {
				return qcMetrics{}, err
			}
			return qcMetrics{
				Bytes:        int64(len(mp3Bytes)),
				SHA256:       shaHex,
				Rev:          shaHex[:8],
				DurationMS:   outProbe.DurationMS,
				LUFS:         round2(outLUFS),
				TruePeakDBTP: round2(outTP),
			}, nil
		}

		if attempt == 5 || outLUFS <= -69.9 {
			break
		}
		gainDB = clampFloat(gainDB+targetLUFS-outLUFS, -24.0, 24.0)
		if outTP > targetTPDB {
			limitLin *= math.Pow(10, (targetTPDB-outTP-0.5)/20.0)
		}
	}

	return qcMetrics{}, fmt.Errorf(
		"output clip failed strict QC: lufs=%.2f (want [%.1f, %.1f]), true_peak=%.2f (max %.1f)",
		lastLUFS, targetLUFS-lufsToleranceDB, targetLUFS+lufsToleranceDB, lastTP, targetTPDB,
	)
}

func checkMP3QC(ctx context.Context, mp3Path string) (qcMetrics, error) {
	probe, err := probeAudio(ctx, mp3Path)
	if err != nil {
		return qcMetrics{}, err
	}
	if err := validateMP3Format(probe); err != nil {
		return qcMetrics{}, err
	}
	lufs, tp, err := measurePaddedEbur128(ctx, mp3Path)
	if err != nil {
		return qcMetrics{}, err
	}
	if lufs <= -69.9 || lufs < targetLUFS-lufsToleranceDB || lufs > targetLUFS+lufsToleranceDB || tp > targetTPDB {
		return qcMetrics{}, fmt.Errorf(
			"QC out of bounds: lufs=%.2f (want [%.1f, %.1f]), true_peak=%.2f (max %.1f)",
			lufs, targetLUFS-lufsToleranceDB, targetLUFS+lufsToleranceDB, tp, targetTPDB,
		)
	}
	shaHex, size, err := sha256File(mp3Path)
	if err != nil {
		return qcMetrics{}, err
	}
	return qcMetrics{
		Bytes:        size,
		SHA256:       shaHex,
		Rev:          shaHex[:8],
		DurationMS:   probe.DurationMS,
		LUFS:         round2(lufs),
		TruePeakDBTP: round2(tp),
	}, nil
}

func validateMP3Format(p probeInfo) error {
	if p.CodecName != "mp3" {
		return fmt.Errorf("unexpected codec %q, want mp3", p.CodecName)
	}
	if p.SampleRate != audioSampleRate {
		return fmt.Errorf("unexpected sample rate %d Hz, want %d Hz", p.SampleRate, audioSampleRate)
	}
	if p.Channels != audioChannels {
		return fmt.Errorf("unexpected channels %d, want %d", p.Channels, audioChannels)
	}
	if p.DurationMS < minDurationMS {
		return fmt.Errorf("duration %d ms < %d ms", p.DurationMS, minDurationMS)
	}
	return nil
}

func measurePaddedEbur128(ctx context.Context, audioPath string) (float64, float64, error) {
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-nostats",
		"-i", audioPath,
		"-af", "adelay=600|600,apad=pad_dur=0.6,ebur128=peak=true",
		"-f", "null", "-",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return 0, 0, fmt.Errorf("ffmpeg ebur128: %w: %s", err, tailString(stderr.String(), 400))
	}

	errText := stderr.String()
	lufsMatches := reEburLUFS.FindAllStringSubmatch(errText, -1)
	tpMatches := reEburTP.FindAllStringSubmatch(errText, -1)
	if len(lufsMatches) == 0 || len(tpMatches) == 0 {
		return 0, 0, fmt.Errorf("failed to parse ebur128 metrics from ffmpeg output")
	}

	lufs, err := strconv.ParseFloat(lufsMatches[len(lufsMatches)-1][1], 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse ebur128 LUFS %q: %w", lufsMatches[len(lufsMatches)-1][1], err)
	}
	tp, err := strconv.ParseFloat(tpMatches[len(tpMatches)-1][1], 64)
	if err != nil {
		return 0, 0, fmt.Errorf("parse ebur128 true peak %q: %w", tpMatches[len(tpMatches)-1][1], err)
	}
	return lufs, tp, nil
}

func probeAudio(ctx context.Context, audioPath string) (probeInfo, error) {
	cmd := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-select_streams", "a:0",
		"-show_entries", "format=duration:stream=codec_name,sample_rate,channels",
		"-of", "json",
		audioPath,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return probeInfo{}, fmt.Errorf("ffprobe: %w: %s", err, strings.TrimSpace(stderr.String()))
	}

	var parsed struct {
		Streams []struct {
			CodecName  string `json:"codec_name"`
			SampleRate any    `json:"sample_rate"`
			Channels   int    `json:"channels"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		return probeInfo{}, fmt.Errorf("decode ffprobe json: %w", err)
	}
	if len(parsed.Streams) == 0 {
		return probeInfo{}, fmt.Errorf("ffprobe found no audio stream in %s", audioPath)
	}
	dur, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64)
	if err != nil || math.IsNaN(dur) || math.IsInf(dur, 0) {
		return probeInfo{}, fmt.Errorf("invalid ffprobe duration %q", parsed.Format.Duration)
	}
	sr, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(parsed.Streams[0].SampleRate)))
	if err != nil {
		return probeInfo{}, fmt.Errorf("invalid ffprobe sample_rate %v", parsed.Streams[0].SampleRate)
	}
	return probeInfo{
		CodecName:   parsed.Streams[0].CodecName,
		SampleRate:  sr,
		Channels:    parsed.Streams[0].Channels,
		DurationSec: dur,
		DurationMS:  int(math.Round(dur * 1000)),
	}, nil
}

func runCmd(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return fmt.Errorf("%w: %s", err, tailString(msg, 400))
		}
		return err
	}
	return nil
}

func tailString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	if len(s) <= maxLen {
		return s
	}
	return s[len(s)-maxLen:]
}

func clampFloat(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
