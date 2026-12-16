package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type nemoClient struct {
	endpoint string
	speaker  int
	http     *http.Client
}

type nemoServerInfo struct {
	Version        string
	SpeakerName    string
	StyleName      string
	DefaultVoiceID string
}

type nemoSpeaker struct {
	Name   string `json:"name"`
	Styles []struct {
		ID   int    `json:"id"`
		Name string `json:"name"`
	} `json:"styles"`
}

type httpStatusError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e *httpStatusError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.Status, e.Body)
	}
	return fmt.Sprintf("%s %s: HTTP %d", e.Method, e.Path, e.Status)
}

func (e *httpStatusError) retryable() bool {
	return e.Status == http.StatusTooManyRequests || e.Status >= http.StatusInternalServerError
}

func newNemoClient(endpoint string, speaker int) *nemoClient {
	return &nemoClient{
		endpoint: strings.TrimRight(strings.TrimSpace(endpoint), "/"),
		speaker:  speaker,
		http:     &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *nemoClient) checkHealthAndResolveVoice(ctx context.Context) (nemoServerInfo, error) {
	verRaw, err := c.doRequest(ctx, http.MethodGet, "/version", nil, nil)
	if err != nil {
		return nemoServerInfo{}, fmt.Errorf("GET /version: %w", err)
	}
	var version string
	if err := json.Unmarshal(verRaw, &version); err != nil {
		version = strings.TrimSpace(strings.Trim(string(verRaw), "\"\r\n "))
	}
	if version == "" {
		return nemoServerInfo{}, fmt.Errorf("GET /version returned empty version")
	}

	spkRaw, err := c.doRequest(ctx, http.MethodGet, "/speakers", nil, nil)
	if err != nil {
		return nemoServerInfo{}, fmt.Errorf("GET /speakers: %w", err)
	}
	var speakers []nemoSpeaker
	if err := json.Unmarshal(spkRaw, &speakers); err != nil {
		return nemoServerInfo{}, fmt.Errorf("decode /speakers: %w", err)
	}
	for _, sp := range speakers {
		for _, st := range sp.Styles {
			if st.ID == c.speaker {
				voiceID := fmt.Sprintf("nemo-%s-%s-id%d", sp.Name, st.Name, st.ID)
				return nemoServerInfo{
					Version:        version,
					SpeakerName:    sp.Name,
					StyleName:      st.Name,
					DefaultVoiceID: voiceID,
				}, nil
			}
		}
	}
	return nemoServerInfo{}, fmt.Errorf("speaker style id %d not found in /speakers", c.speaker)
}

func (c *nemoClient) synthesizeWithRetry(ctx context.Context, rec PlanRecord, retries int) ([]byte, error) {
	maxAttempts := max(1, retries+1)
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		wav, err := c.synthesize(ctx, rec)
		if err == nil {
			return wav, nil
		}
		lastErr = err
		if !isRetryableError(err) || attempt == maxAttempts-1 {
			break
		}
		backoff := time.Duration(100*(1<<min(attempt, 4))) * time.Millisecond
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
	}
	return nil, lastErr
}

func isRetryableError(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var statusErr *httpStatusError
	if errors.As(err, &statusErr) {
		return statusErr.retryable()
	}
	var nonRetry *nonRetryableError
	return !errors.As(err, &nonRetry)
}

type nonRetryableError struct {
	err error
}

func (e *nonRetryableError) Error() string { return e.err.Error() }
func (e *nonRetryableError) Unwrap() error { return e.err }

func (c *nemoClient) synthesize(ctx context.Context, rec PlanRecord) ([]byte, error) {
	spkStr := strconv.Itoa(c.speaker)

	aqRaw, err := c.doRequest(ctx, http.MethodPost, "/audio_query", url.Values{
		"speaker": {spkStr},
		"text":    {rec.TTSText},
	}, nil)
	if err != nil {
		return nil, err
	}
	aq, err := decodeJSONMap(aqRaw)
	if err != nil {
		return nil, &nonRetryableError{err: fmt.Errorf("decode /audio_query: %w", err)}
	}

	if rec.KanaInput != "" {
		apRaw, err := c.doRequest(ctx, http.MethodPost, "/accent_phrases", url.Values{
			"speaker": {spkStr},
			"text":    {rec.KanaInput},
			"is_kana": {"true"},
		}, nil)
		if err != nil {
			return nil, err
		}
		phrases, err := decodeJSONSlice(apRaw)
		if err != nil {
			return nil, &nonRetryableError{err: fmt.Errorf("decode /accent_phrases: %w", err)}
		}
		aq["accent_phrases"] = phrases
	} else if rec.Accent != nil || (rec.Kind == "word" && len(rec.Pitch) > 0) {
		phrases, err := extractAccentPhrases(aq)
		if err != nil {
			return nil, &nonRetryableError{err: err}
		}
		if rec.Accent != nil {
			if len(phrases) != 1 {
				return nil, &nonRetryableError{err: fmt.Errorf("accent override requires 1 accent phrase, got %d", len(phrases))}
			}
			moras, err := extractMoras(phrases[0])
			if err != nil {
				return nil, &nonRetryableError{err: err}
			}
			desired := *rec.Accent
			if desired == 0 {
				desired = len(moras)
			}
			if desired < 1 || desired > len(moras) {
				return nil, &nonRetryableError{err: fmt.Errorf("accent %d out of range for %d moras", *rec.Accent, len(moras))}
			}
			cur, _ := jsonInt(phrases[0]["accent"])
			if desired != cur {
				phrases[0]["accent"] = desired
				updated, err := c.updateMoraData(ctx, spkStr, phrases)
				if err != nil {
					return nil, err
				}
				aq["accent_phrases"] = updated
			}
		} else if len(phrases) == 1 {
			moras, err := extractMoras(phrases[0])
			if err != nil {
				return nil, &nonRetryableError{err: err}
			}
			desired := rec.Pitch[0]
			if desired == 0 {
				desired = len(moras)
			}
			cur, _ := jsonInt(phrases[0]["accent"])
			if 1 <= desired && desired <= len(moras) && desired != cur {
				phrases[0]["accent"] = desired
				updated, err := c.updateMoraData(ctx, spkStr, phrases)
				if err != nil {
					return nil, err
				}
				aq["accent_phrases"] = updated
			}
		}
	}

	if len(rec.Adjustments) > 0 {
		if err := applyMoraAdjustments(aq, rec.Adjustments); err != nil {
			return nil, &nonRetryableError{err: err}
		}
	}

	aq["outputSamplingRate"] = audioSampleRate
	aq["outputStereo"] = false
	delete(aq, "kana")

	body, err := json.Marshal(aq)
	if err != nil {
		return nil, &nonRetryableError{err: fmt.Errorf("marshal synthesis AudioQuery: %w", err)}
	}
	wav, err := c.doRequest(ctx, http.MethodPost, "/synthesis", url.Values{"speaker": {spkStr}}, body)
	if err != nil {
		return nil, err
	}
	if len(wav) == 0 {
		return nil, fmt.Errorf("POST /synthesis returned empty WAV")
	}
	return wav, nil
}

func (c *nemoClient) updateMoraData(ctx context.Context, speakerStr string, phrases []map[string]any) ([]map[string]any, error) {
	body, err := json.Marshal(phrases)
	if err != nil {
		return nil, &nonRetryableError{err: fmt.Errorf("marshal /mora_data payload: %w", err)}
	}
	raw, err := c.doRequest(ctx, http.MethodPost, "/mora_data", url.Values{"speaker": {speakerStr}}, body)
	if err != nil {
		return nil, err
	}
	updated, err := decodeJSONSlice(raw)
	if err != nil {
		return nil, &nonRetryableError{err: fmt.Errorf("decode /mora_data: %w", err)}
	}
	return updated, nil
}

func (c *nemoClient) doRequest(ctx context.Context, method, path string, query url.Values, body []byte) ([]byte, error) {
	u := c.endpoint + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var bodyReader io.Reader
	if body != nil {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bodyReader)
	if err != nil {
		return nil, &nonRetryableError{err: err}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(raw))
		if len(msg) > 512 {
			msg = msg[:512]
		}
		return nil, &httpStatusError{Method: method, Path: path, Status: resp.StatusCode, Body: msg}
	}
	return raw, nil
}

func decodeJSONMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	return m, nil
}

func decodeJSONSlice(raw []byte) ([]map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var out []map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func extractAccentPhrases(aq map[string]any) ([]map[string]any, error) {
	raw, ok := aq["accent_phrases"]
	if !ok || raw == nil {
		return nil, nil
	}
	if typed, ok := raw.([]map[string]any); ok {
		return typed, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected accent_phrases type %T", raw)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unexpected accent_phrase element type %T", item)
		}
		out = append(out, m)
	}
	aq["accent_phrases"] = out
	return out, nil
}

func extractMoras(phrase map[string]any) ([]map[string]any, error) {
	raw, ok := phrase["moras"]
	if !ok || raw == nil {
		return nil, nil
	}
	if typed, ok := raw.([]map[string]any); ok {
		return typed, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected moras type %T", raw)
	}
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("unexpected mora element type %T", item)
		}
		out = append(out, m)
	}
	phrase["moras"] = out
	return out, nil
}

func applyMoraAdjustments(aq map[string]any, adjustments []MoraAdjustment) error {
	phrases, err := extractAccentPhrases(aq)
	if err != nil {
		return err
	}
	var allMoras []map[string]any
	for _, phrase := range phrases {
		moras, err := extractMoras(phrase)
		if err != nil {
			return err
		}
		allMoras = append(allMoras, moras...)
	}
	for _, adj := range adjustments {
		if adj.Index < 0 || adj.Index >= len(allMoras) {
			return fmt.Errorf("adjustment index %d out of range for %d moras", adj.Index, len(allMoras))
		}
		mora := allMoras[adj.Index]
		moraText, _ := mora["text"].(string)
		if moraText != adj.Text {
			return fmt.Errorf("adjustment mora[%d] text = %q, want %q", adj.Index, moraText, adj.Text)
		}
		if adj.ConsonantLength != nil {
			mora["consonant_length"] = *adj.ConsonantLength
		}
		if adj.VowelLength != nil {
			mora["vowel_length"] = *adj.VowelLength
		}
		if adj.Pitch != nil {
			mora["pitch"] = *adj.Pitch
		}
	}
	return nil
}

func jsonInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i), true
		}
		if f, err := n.Float64(); err == nil {
			return int(f), true
		}
	}
	return 0, false
}
