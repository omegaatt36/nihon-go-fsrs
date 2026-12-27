package editor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultVoicevoxEndpoint = "http://127.0.0.1:50121"
	DefaultVoicevoxSpeaker  = 10005
)

// TTSClient calls a local VOICEVOX / VOICEVOX Nemo HTTP engine to synthesize
// preview audio without extra dependencies.
type TTSClient struct {
	Endpoint   string
	Speaker    int
	HTTPClient *http.Client
}

// Synthesize calls /audio_query then /synthesis and returns WAV bytes.
func (c *TTSClient) Synthesize(ctx context.Context, text string) ([]byte, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, errors.New("empty text for TTS preview")
	}
	endpoint := strings.TrimRight(strings.TrimSpace(c.Endpoint), "/")
	if endpoint == "" {
		endpoint = DefaultVoicevoxEndpoint
	}
	speaker := c.Speaker
	if speaker == 0 {
		speaker = DefaultVoicevoxSpeaker
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}

	spk := strconv.Itoa(speaker)
	queryURL := endpoint + "/audio_query?speaker=" + url.QueryEscape(spk) + "&text=" + url.QueryEscape(text)
	queryReq, err := http.NewRequestWithContext(ctx, http.MethodPost, queryURL, nil)
	if err != nil {
		return nil, err
	}
	queryResp, err := client.Do(queryReq)
	if err != nil {
		return nil, fmt.Errorf("VOICEVOX Nemo unreachable at %s: %w", endpoint, err)
	}
	defer queryResp.Body.Close()
	queryBody, err := io.ReadAll(queryResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read /audio_query response: %w", err)
	}
	if queryResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VOICEVOX /audio_query HTTP %d: %s", queryResp.StatusCode, truncateText(queryBody, 200))
	}

	synthURL := endpoint + "/synthesis?speaker=" + url.QueryEscape(spk)
	synthReq, err := http.NewRequestWithContext(ctx, http.MethodPost, synthURL, bytes.NewReader(queryBody))
	if err != nil {
		return nil, err
	}
	synthReq.Header.Set("Content-Type", "application/json")
	synthResp, err := client.Do(synthReq)
	if err != nil {
		return nil, fmt.Errorf("VOICEVOX /synthesis failed at %s: %w", endpoint, err)
	}
	defer synthResp.Body.Close()
	wav, err := io.ReadAll(synthResp.Body)
	if err != nil {
		return nil, fmt.Errorf("read /synthesis response: %w", err)
	}
	if synthResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("VOICEVOX /synthesis HTTP %d: %s", synthResp.StatusCode, truncateText(wav, 200))
	}
	return wav, nil
}

// AudioPlayer plays WAV preview clips through an installed system audio tool,
// cancelling any previous clip when a new one starts.
type AudioPlayer struct {
	mu     sync.Mutex
	cancel context.CancelFunc
}

type playerCandidate struct {
	bin  string
	args func(path string) []string
}

var audioPlayers = []playerCandidate{
	{bin: "pw-play", args: func(p string) []string { return []string{p} }},
	{bin: "paplay", args: func(p string) []string { return []string{p} }},
	{bin: "aplay", args: func(p string) []string { return []string{"-q", p} }},
	{bin: "ffplay", args: func(p string) []string { return []string{"-nodisp", "-autoexit", "-loglevel", "error", p} }},
	{bin: "afplay", args: func(p string) []string { return []string{p} }},
}

// PlayWAV writes wav to a temporary file and plays it with the first available
// system player. Canceling via Stop or starting another clip returns nil.
func (p *AudioPlayer) PlayWAV(ctx context.Context, wav []byte) error {
	bin, argsFn, err := findAudioPlayer()
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp("", "nihongo-tts-*.wav")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(wav); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	playCtx, cancel := context.WithCancel(ctx)
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
	}
	p.cancel = cancel
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		cancel()
		p.cancel = nil
		p.mu.Unlock()
	}()

	cmd := exec.CommandContext(playCtx, bin, argsFn(tmpPath)...)
	if err := cmd.Run(); err != nil {
		if errors.Is(playCtx.Err(), context.Canceled) {
			return nil
		}
		return fmt.Errorf("audio playback via %s failed: %w", bin, err)
	}
	return nil
}

// Stop cancels any active audio playback.
func (p *AudioPlayer) Stop() {
	if p == nil {
		return
	}
	p.mu.Lock()
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
	p.mu.Unlock()
}

func findAudioPlayer() (string, func(string) []string, error) {
	for _, c := range audioPlayers {
		if path, err := exec.LookPath(c.bin); err == nil {
			return path, c.args, nil
		}
	}
	return "", nil, errors.New("no audio player found (tried pw-play, paplay, aplay, ffplay, afplay)")
}

func truncateText(b []byte, limit int) string {
	s := strings.TrimSpace(string(b))
	if len(s) > limit {
		return s[:limit] + "..."
	}
	return s
}
