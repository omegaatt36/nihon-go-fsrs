package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

const defaultTextModel = "gemini-helium"

// Prompt is one question. WAV replaces Text, and Schema asks for JSON of that shape.
type Prompt struct {
	Instruction string
	Text        string
	WAV         []byte
	Schema      map[string]any
}

func (p Prompt) payload(thinking bool) map[string]any {
	part := map[string]any{"text": p.Text}
	if p.WAV != nil {
		part = map[string]any{"inlineData": map[string]string{"mimeType": "audio/wav", "data": base64.StdEncoding.EncodeToString(p.WAV)}}
	}
	config := map[string]any{"maxOutputTokens": outputTokens}
	if p.Schema != nil {
		config["responseMimeType"] = "application/json"
		config["responseSchema"] = p.Schema
	}
	if thinking {
		config["thinkingConfig"] = map[string]any{"thinkingLevel": thinkingLevel}
	}
	return map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]string{{"text": p.Instruction}}},
		"contents":          []map[string]any{{"role": "user", "parts": []map[string]any{part}}},
		"generationConfig":  config,
	}
}

type textModel struct {
	key        string
	endpoint   string
	client     *http.Client
	noThinking atomic.Bool
}

func newTextModel(key, model string, transport http.RoundTripper) *textModel {
	if model == "" {
		model = defaultTextModel
	}
	return &textModel{
		key: key, endpoint: "https://generativelanguage.googleapis.com/v1beta/models/" + url.PathEscape(model) + ":generateContent",
		client: &http.Client{
			Transport: transport, Timeout: 20 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

const outputTokens = 4096

const thinkingLevel = "low"

var errThinkingRejected = errors.New("model rejected the thinking setting")

func (t *textModel) generate(ctx context.Context, prompt Prompt) (string, error) {
	if !t.noThinking.Load() {
		answer, err := t.post(ctx, prompt, true)
		if !errors.Is(err, errThinkingRejected) {
			return answer, err
		}
		if t.noThinking.CompareAndSwap(false, true) {
			slog.WarnContext(ctx, "Gemini text model rejected the thinking setting; sending requests without it")
		}
	}
	return t.post(ctx, prompt, false)
}

func (t *textModel) post(ctx context.Context, prompt Prompt, thinking bool) (string, error) {
	body, err := json.Marshal(prompt.payload(thinking))
	if err != nil {
		return "", fmt.Errorf("encode model request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.endpoint, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build model request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", t.key)
	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("send model request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		if thinking && resp.StatusCode == http.StatusBadRequest {
			detail, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<10))
			if strings.Contains(strings.ToLower(string(detail)), "thinking") {
				return "", errThinkingRejected
			}
		}
		return "", fmt.Errorf("model status %d", resp.StatusCode)
	}
	var result struct {
		PromptFeedback struct{ BlockReason string }
		UsageMetadata  struct{ ThoughtsTokenCount, CandidatesTokenCount int }
		Candidates     []struct {
			FinishReason string
			Content      struct {
				Parts []struct {
					Text    string
					Thought bool
				}
			}
		}
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); err != nil {
		return "", fmt.Errorf("decode model response: %w", err)
	}
	var answer strings.Builder
	var finish string
	if len(result.Candidates) > 0 {
		finish = result.Candidates[0].FinishReason
		for _, part := range result.Candidates[0].Content.Parts {
			if !part.Thought {
				answer.WriteString(part.Text)
			}
		}
	}
	cut := finish == "MAX_TOKENS" && prompt.Schema != nil
	if cut || strings.TrimSpace(answer.String()) == "" {
		return "", fmt.Errorf("model returned no answer (finishReason=%q blockReason=%q thoughtsTokenCount=%d candidatesTokenCount=%d)",
			finish, result.PromptFeedback.BlockReason, result.UsageMetadata.ThoughtsTokenCount, result.UsageMetadata.CandidatesTokenCount)
	}
	return answer.String(), nil
}
