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

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	defaultLiveModel = "gemini-4-live"
	authTokensURL    = "https://generativelanguage.googleapis.com/v1beta/auth_tokens"
	// liveSessionTTL is the token's expireTime, the server-side cap on one
	// conversation's length and so on its cost.
	liveSessionTTL = 15 * time.Minute
	// liveStartWindow is how long the browser has to open the WebSocket
	// after the token is minted.
	liveStartWindow = time.Minute
	// These process-local limits bound credit exposure even for valid identities.
	// Restarting the server resets them; multiple replicas need a shared limiter.
	liveAttemptCooldown = 30 * time.Second
	liveIssuanceWindow  = time.Hour
	liveIssuanceLimit   = 20
	liveActiveLimit     = 4
	liveTrackedUsers    = 256
)

// LiveToken lets a browser open one Live conversation by itself.
type LiveToken struct {
	Token string
	// Model is the Live model id, without the "models/" prefix.
	Model     string
	ExpiresAt time.Time
}

// LiveReservation holds a learner's place for one Live conversation. Close
// gives it back unless Mint succeeded.
type LiveReservation struct {
	service *Service
	userID  int64
	// free marks a conversation that no limit counts.
	free    bool
	release func()
	minted  bool
}

// ReserveLive takes a place for one conversation before any other work is
// done for it. free skips every limit, for the admin who pays the bill.
func (s *Service) ReserveLive(ctx context.Context, call Call, free bool) (*LiveReservation, error) {
	r := &LiveReservation{service: s, userID: call.UserID, free: free}
	if free {
		return r, nil
	}
	if retry := s.gate.reserve(call.UserID, call.Now); retry > 0 {
		return nil, &LimitError{Reason: LiveBusy, RetryAfter: retry}
	}
	release, err := s.reserveDaily(ctx, call, domain.AILive)
	if err != nil {
		s.gate.finish(call.UserID, false, time.Now())
		return nil, err
	}
	r.release = release
	return r, nil
}

// Mint asks Gemini for the conversation's token.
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

// Close ends the reservation; call it once.
func (r *LiveReservation) Close() {
	if r.free {
		return
	}
	if !r.minted {
		r.release()
	}
	r.service.gate.finish(r.userID, r.minted, time.Now())
}

// liveGate limits how many conversations run at once and start per hour.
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

// reserve runs before any upstream work. Successful sessions occupy their slot
// until token expiry because the server cannot observe the browser WebSocket.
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

// liveTokens mints single-use Gemini Live ephemeral tokens, so the browser
// can open the Live API WebSocket itself without ever holding the API key.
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

// mint asks the Gemini API for a one-session token locked to this endpoint's
// model and audio responses, so a leaked token cannot select another model.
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
