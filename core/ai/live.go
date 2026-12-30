package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	defaultLiveModel    = "gemini-4-live"
	authTokensURL       = "https://generativelanguage.googleapis.com/v1beta/auth_tokens"
	liveSessionTTL      = 15 * time.Minute
	liveStartWindow     = time.Minute
	liveAttemptCooldown = 30 * time.Second
	liveIssuanceWindow  = time.Hour
	liveIssuanceLimit   = 20
	liveActiveLimit     = 4
	liveTrackedUsers    = 256
)

// LiveToken lets the learner's browser open one voice conversation without the API key.
type LiveToken struct {
	Token     string
	Model     string
	ExpiresAt time.Time
}

type LiveReservation struct {
	service *Service
	userID  int64
	free    bool
	release func()
	minted  bool
}

// ReserveLive takes a place for one conversation. With free set, no limit applies.
// Close the reservation when done; without a token it gives the place back.
func (s *Service) ReserveLive(ctx context.Context, call Call, free bool) (*LiveReservation, error) {
	r := &LiveReservation{service: s, userID: call.UserID, free: free}
	if free {
		return r, nil
	}
	if retry := s.gate.reserve(call.UserID, call.Now); retry > 0 {
		return nil, &LimitError{Reason: LiveBusy, RetryAfter: retry}
	}
	release, err := s.reserveDaily(ctx, call, Live)
	if err != nil {
		s.gate.finish(call.UserID, false, time.Now())
		return nil, err
	}
	r.release = release
	return r, nil
}

func (r *LiveReservation) Mint(ctx context.Context) (LiveToken, error) {
	now := time.Now()
	expires := now.Add(liveSessionTTL)
	token, err := r.service.live.mint(ctx, expires, now.Add(liveStartWindow))
	if err != nil {
		return LiveToken{}, err
	}
	r.minted = true
	return LiveToken{Token: token, Model: r.service.live.model, ExpiresAt: expires}, nil
}

func (r *LiveReservation) Close() {
	if r.free {
		return
	}
	if !r.minted {
		r.release()
	}
	r.service.gate.finish(r.userID, r.minted, time.Now())
}

type liveGate struct {
	mu      sync.Mutex
	users   map[int64]liveSlot
	issued  []time.Time
	pending int
}

type liveSlot struct {
	nextAttempt time.Time
	activeUntil time.Time
	pending     bool
}

func (g *liveGate) reserve(userID int64, now time.Time) time.Duration {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.users == nil {
		g.users = make(map[int64]liveSlot)
	}
	active := 0
	retry := liveSessionTTL
	for id, state := range g.users {
		if !state.pending && !now.Before(state.activeUntil) && !now.Before(state.nextAttempt) {
			delete(g.users, id)
			continue
		}
		if state.pending || now.Before(state.activeUntil) {
			active++
			retry = min(retry, max(time.Second, state.activeUntil.Sub(now)))
		}
	}
	for len(g.issued) > 0 && !now.Before(g.issued[0].Add(liveIssuanceWindow)) {
		g.issued = g.issued[1:]
	}
	state, exists := g.users[userID]
	if state.pending || now.Before(state.activeUntil) || now.Before(state.nextAttempt) {
		until := state.activeUntil
		if state.nextAttempt.After(until) {
			until = state.nextAttempt
		}
		return max(time.Second, until.Sub(now))
	}
	if active >= liveActiveLimit {
		return retry
	}
	if len(g.issued)+g.pending >= liveIssuanceLimit {
		if len(g.issued) > 0 {
			return max(time.Second, g.issued[0].Add(liveIssuanceWindow).Sub(now))
		}
		return liveAttemptCooldown
	}
	if !exists && len(g.users) >= liveTrackedUsers {
		return liveAttemptCooldown
	}
	g.users[userID] = liveSlot{
		nextAttempt: now.Add(liveAttemptCooldown),
		activeUntil: now.Add(liveSessionTTL),
		pending:     true,
	}
	g.pending++
	return 0
}

func (g *liveGate) finish(userID int64, success bool, now time.Time) {
	g.mu.Lock()
	defer g.mu.Unlock()
	state := g.users[userID]
	state.pending = false
	g.pending--
	if success {
		g.issued = append(g.issued, now)
	} else {
		state.activeUntil = time.Time{}
	}
	g.users[userID] = state
}

type liveTokens struct {
	apiKey   string
	model    string
	tokenURL string
	client   *http.Client
}

func newLiveTokens(apiKey, model string, transport http.RoundTripper) *liveTokens {
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultLiveModel
	}
	return &liveTokens{apiKey: apiKey, model: model, tokenURL: authTokensURL, client: &http.Client{Transport: transport, Timeout: 10 * time.Second}}
}

func (t *liveTokens) mint(ctx context.Context, expire, newSessionExpire time.Time) (string, error) {
	body, err := json.Marshal(map[string]any{
		"uses":                 1,
		"expireTime":           expire.UTC().Format(time.RFC3339),
		"newSessionExpireTime": newSessionExpire.UTC().Format(time.RFC3339),
		"fieldMask":            "model,generationConfig.responseModalities",
		"bidiGenerateContentSetup": map[string]any{
			"model":            "models/" + t.model,
			"generationConfig": map[string]any{"responseModalities": []string{"AUDIO"}},
		},
	})
	if err != nil {
		return "", fmt.Errorf("encode token request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.tokenURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", t.apiKey)

	resp, err := t.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
	if err != nil {
		return "", fmt.Errorf("read token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request status %d: %s", resp.StatusCode, raw)
	}
	var out struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.Name == "" {
		return "", fmt.Errorf("token response has no name: %s", raw)
	}
	return out.Name, nil
}
