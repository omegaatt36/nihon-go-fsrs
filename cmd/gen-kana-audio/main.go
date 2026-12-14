package main

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func main() {
	endpoint := flag.String("endpoint", "http://127.0.0.1:50021", "base URL of a running VOICEVOX ENGINE")
	speaker := flag.Int("speaker", 2, "VOICEVOX style ID to render with (2 = 四国めたん ノーマル)")
	bitrate := flag.String("audio-bitrate", "32k", "ffmpeg bitrate for the stored mp3s")
	dataDir := flag.String("data-dir", filepath.Join("tmp", "data-pack"), "data pack directory receiving kana-audio.json")
	audioDir := flag.String("audio-dir", filepath.Join("tmp", "audio"), "audio root directory receiving kana/*.mp3 clips")
	flag.Parse()

	voiceName, err := resolveVoice(*endpoint, *speaker)
	if err != nil {
		fmt.Fprintf(os.Stderr, "resolve voice: %v\n", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "voice: %s (style %d)\n", voiceName, *speaker)

	outDir := filepath.Join(*audioDir, "kana")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	tmpDir, err := os.MkdirTemp("", "gen-kana-audio-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer os.RemoveAll(tmpDir)

	var kana []domain.Kana
	kana = append(kana, domain.Gojuon...)
	kana = append(kana, domain.Dakuon...)
	kana = append(kana, domain.Handakuon...)
	kana = append(kana, domain.Yoon...)
	kana = append(kana, domain.Gaikoku...)

	byKana := map[string]string{}
	blobs := map[string][]byte{}

	for _, k := range kana {
		// Synthesize from katakana. open-jtalk reads an isolated hiragana as a
		// particle (は "wa", へ "e"), while katakana phonemizes as "ha"/"he".
		wav := filepath.Join(tmpDir, "k.wav")
		if err := synth(*endpoint, *speaker, k.Katakana, wav); err != nil {
			fmt.Fprintf(os.Stderr, "%s (%s): %v\n", k.Hiragana, k.Romaji, err)
			os.Exit(1)
		}
		raw, err := os.ReadFile(wav)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		mp3, err := encode(raw, *bitrate)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: encode: %v\n", k.Hiragana, err)
			os.Exit(1)
		}

		// Content-addressed like the word clips. Homophones (ぢ/じ, づ/ず) do not
		// collapse: the engine samples, so equal phonemes yield different waveforms.
		sum := md5.Sum(mp3)
		name := hex.EncodeToString(sum[:]) + ".mp3"
		blobs[name] = mp3
		byKana[k.Hiragana] = name
	}

	for name, blob := range blobs {
		if err := os.WriteFile(filepath.Join(outDir, name), blob, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	// Drop clips no kana maps to anymore. Re-synthesis renames every file, so
	// leftovers would accumulate forever without this.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mp3") {
			continue
		}
		if _, ok := blobs[e.Name()]; ok {
			continue
		}
		if err := os.Remove(filepath.Join(outDir, e.Name())); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	manifestPath := filepath.Join(*dataDir, "kana-audio.json")
	if err := emit(manifestPath, byKana); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d kana -> %d clips in %s)\n",
		manifestPath, len(byKana), len(blobs), outDir)
	fmt.Fprintf(os.Stderr, "VOICEVOX terms: if redistributing audio, credit VOICEVOX:%s (https://voicevox.hiroshiba.jp/term/)\n", voiceName)
}

func synth(endpoint string, speaker int, text, out string) error {
	q, err := audioQuery(endpoint, speaker, text)
	if err != nil {
		return err
	}
	body, err := json.Marshal(q)
	if err != nil {
		return fmt.Errorf("marshal audio query: %w", err)
	}
	resp, err := http.Post(endpoint+"/synthesis?speaker="+fmt.Sprint(speaker), "application/json", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("POST /synthesis: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("POST /synthesis: %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	wav, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read /synthesis response: %w", err)
	}
	if len(wav) == 0 {
		return fmt.Errorf("POST /synthesis: empty response")
	}
	return os.WriteFile(out, wav, 0o644)
}

func audioQuery(endpoint string, speaker int, text string) (map[string]any, error) {
	u := endpoint + "/audio_query?text=" + url.QueryEscape(text) + "&speaker=" + fmt.Sprint(speaker)
	resp, err := http.Post(u, "", nil)
	if err != nil {
		return nil, fmt.Errorf("POST /audio_query: %w (is the engine running?)", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("POST /audio_query: %s: %s", resp.Status, strings.TrimSpace(string(b)))
	}
	var q map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&q); err != nil {
		return nil, fmt.Errorf("decode /audio_query response: %w", err)
	}
	return q, nil
}

type voiceInfo struct {
	Name   string `json:"name"`
	Styles []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"styles"`
}

// resolveVoice maps a style ID to its display name so the generated header
// credits the voice that rendered these clips.
func resolveVoice(endpoint string, speaker int) (string, error) {
	resp, err := http.Get(endpoint + "/speakers")
	if err != nil {
		return "", fmt.Errorf("GET /speakers: %w (is the engine running at %s?)", err, endpoint)
	}
	defer resp.Body.Close()
	var voices []voiceInfo
	if err := json.NewDecoder(resp.Body).Decode(&voices); err != nil {
		return "", fmt.Errorf("decode /speakers response: %w", err)
	}
	for _, v := range voices {
		for _, s := range v.Styles {
			if s.ID == speaker {
				name := v.Name
				if s.Name != "" && s.Name != v.Name {
					name += "（" + s.Name + "）"
				}
				return name, nil
			}
		}
	}
	return "", fmt.Errorf("style id %d not found in /speakers", speaker)
}

// encode re-encodes the engine's wav to the same mp3 profile pack-anki stores
// the word clips in, so every clip the Mini App plays decodes the same way.
func encode(wav []byte, bitrate string) ([]byte, error) {
	cmd := exec.Command("ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-i", "pipe:0",
		"-codec:a", "libmp3lame", "-b:a", bitrate, "-ac", "1", "-ar", "24000",
		"-f", "mp3", "pipe:1",
	)
	cmd.Stdin = bytes.NewReader(wav)
	var out, stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out.Bytes(), nil
}

func emit(path string, byKana map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(byKana, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return os.WriteFile(path, raw, 0o644)
}
