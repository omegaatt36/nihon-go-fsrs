package webapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const (
	defaultGeminiLiveModel = "gemini-4-live"
	geminiAuthTokensURL    = "https://generativelanguage.googleapis.com/v1beta/auth_tokens"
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

// liveEndpoint mints single-use Gemini Live ephemeral tokens, so the browser
// can open the Live API WebSocket itself without ever holding the API key.
type liveEndpoint struct {
	apiKey   string
	model    string
	tokenURL string
	client   *http.Client
	digester *practice.Digester

	mu      sync.Mutex
	users   map[int64]liveReservation
	issued  []time.Time
	pending int
}

type liveReservation struct {
	nextAttempt time.Time
	activeUntil time.Time
	pending     bool
}

// reserve runs before any upstream work. Successful sessions occupy their slot
// until token expiry because the server cannot observe the browser WebSocket.
func (e *liveEndpoint) reserve(userID int64, now time.Time) time.Duration {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.users == nil {
		e.users = make(map[int64]liveReservation)
	}
	active := 0
	retry := liveSessionTTL
	for id, state := range e.users {
		if !state.pending && !now.Before(state.activeUntil) && !now.Before(state.nextAttempt) {
			delete(e.users, id)
			continue
		}
		if state.pending || now.Before(state.activeUntil) {
			active++
			retry = min(retry, max(time.Second, state.activeUntil.Sub(now)))
		}
	}
	for len(e.issued) > 0 && !now.Before(e.issued[0].Add(liveIssuanceWindow)) {
		e.issued = e.issued[1:]
	}
	state, exists := e.users[userID]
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
	if len(e.issued)+e.pending >= liveIssuanceLimit {
		if len(e.issued) > 0 {
			return max(time.Second, e.issued[0].Add(liveIssuanceWindow).Sub(now))
		}
		return liveAttemptCooldown
	}
	if !exists && len(e.users) >= liveTrackedUsers {
		return liveAttemptCooldown
	}
	e.users[userID] = liveReservation{
		nextAttempt: now.Add(liveAttemptCooldown),
		activeUntil: now.Add(liveSessionTTL),
		pending:     true,
	}
	e.pending++
	return 0
}

func (e *liveEndpoint) finishReservation(userID int64, success bool, now time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := e.users[userID]
	state.pending = false
	e.pending--
	if success {
		e.issued = append(e.issued, now)
	} else {
		state.activeUntil = time.Time{}
	}
	e.users[userID] = state
}

func newLiveEndpoint(apiKey, model string, digester *practice.Digester) *liveEndpoint {
	model = strings.TrimSpace(model)
	if model == "" {
		model = defaultGeminiLiveModel
	}
	return &liveEndpoint{
		apiKey:   apiKey,
		model:    model,
		tokenURL: geminiAuthTokensURL,
		client:   &http.Client{Timeout: 10 * time.Second},
		digester: digester,
	}
}

// liveTokenResponse is the JSON /ui/api/live-token returns. SystemInstruction
// is the learner's own study digest, so it needs no secrecy: the browser
// sends it in its setup message instead of the token locking it in.
// SessionID names the recorded conversation the browser uploads its transcript
// to; it is zero when no store is configured. Review says the conversation's
// vocabulary answers can be checked and written back afterwards.
type liveTokenResponse struct {
	SessionID         int64     `json:"session_id"`
	Review            bool      `json:"review"`
	Token             string    `json:"token"`
	Model             string    `json:"model"`
	SystemInstruction string    `json:"system_instruction"`
	ExpiresAt         time.Time `json:"expires_at"`
}

// liveAllowed reports whether userID may spend Gemini credit. Every token is
// billable, so guests never may, and other accounts only when the settings or
// the admin give them AI; dev mode has no identity at all and is the only
// exception.
func (h *Handler) liveAllowed(ctx context.Context, userID int64) bool {
	return h.devMode || userID > 0 && (h.isAdmin(userID) || h.access.Rights(ctx, userID).AI)
}

func (h *Handler) handleLivePage(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AILive) {
		renderError(w, r, http.StatusForbidden, "live chat requires an allowlisted Telegram user")
		return
	}
	plans := h.liveMissions(r.Context(), userID, h.learnerNow(r, userID, time.Now()))
	selected := r.URL.Query().Get("mission")
	if _, ok := domain.FindRolePlayScenario(selected); !ok {
		selected = ""
	}
	if err := h.render(w, r, "live", struct {
		Missions []practice.Mission
		Selected string
	}{plans, selected}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render live", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) handleLiveToken(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, domain.AILive) {
		renderError(w, r, http.StatusForbidden, "live chat requires an allowlisted Telegram user")
		return
	}

	mission := r.URL.Query().Get("mission")
	scene, found := domain.FindRolePlayScenario(mission)
	if mission != "" && !found {
		renderError(w, r, http.StatusBadRequest, "unknown speaking mission")
		return
	}

	now := time.Now()
	minted := false
	// The admin pays the bill and is the one tuning the prompt, so the
	// per-user reservation and the shared and daily caps would only get in the way.
	if !h.isAdmin(userID) {
		if retry := h.live.reserve(userID, now); retry > 0 {
			w.Header().Set("Retry-After", strconv.FormatInt(int64((retry+time.Second-1)/time.Second), 10))
			renderError(w, r, http.StatusTooManyRequests, "live session limit reached; try again later")
			return
		}
		defer func() { h.live.finishReservation(userID, minted, time.Now()) }()
		release, ok := h.reserveAIUse(w, r, userID, domain.AILive)
		if !ok {
			return
		}
		defer func() {
			if !minted {
				release()
			}
		}()
	}
	localNow := h.learnerNow(r, userID, now)
	var digest practice.Digest
	var pattern string
	var err error
	if found {
		for _, plan := range h.liveMissions(r.Context(), userID, localNow) {
			if plan.ID == mission {
				digest.Items = plan.Items()
				pattern = plan.Pattern
				break
			}
		}
	} else {
		digest, err = h.live.digester.Today(r.Context(), userID, localNow)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to build study digest", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to load today's progress")
		return
	}

	expires := now.Add(liveSessionTTL)
	token, err := h.live.mint(r.Context(), expires, now.Add(liveStartWindow))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to mint live token", "error", err)
		renderError(w, r, http.StatusBadGateway, "failed to start live session")
		return
	}
	minted = true

	var instruction string
	if found {
		instruction = domain.MissionPrefix + scene.ID + "\n" + missionInstruction(h.tutor(r).LiveMission(scene), digest) + "\nInvite the learner to use this pattern naturally: " + pattern
	} else {
		instruction = liveCoachInstruction(h.tutor(r).LiveCoach, digest, requestLocale(r))
	}
	var sessionID int64
	if h.liveSessions != nil {
		// A failed record costs only the transcript, not the conversation.
		sessionID, err = h.liveSessions.StartLiveSession(r.Context(), userID, now, h.live.model, instruction)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to record live session", "error", err)
		}
	}
	if sessionID > 0 && h.liveReviews != nil {
		if err := h.liveReviews.SaveLiveItems(r.Context(), userID, sessionID, liveItems(digest)); err != nil {
			slog.WarnContext(r.Context(), "failed to record live items", "error", err)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(liveTokenResponse{
		SessionID:         sessionID,
		Review:            sessionID > 0 && h.liveReviews != nil,
		Token:             token,
		Model:             "models/" + h.live.model,
		SystemInstruction: instruction,
		ExpiresAt:         expires,
	}); err != nil {
		slog.WarnContext(r.Context(), "failed to encode live token response", "error", err)
	}
}

const (
	maxLiveTranscriptBytes = 256 << 10
	maxLiveTurns           = 2000
	adminLiveSessionLimit  = 50
)

// handleLiveTranscript stores the browser's transcript of its own session. The
// browser sends the whole transcript every time, so a lost upload is repaired by the next.
func (h *Handler) handleLiveTranscript(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.liveAllowed(r.Context(), userID) {
		renderError(w, r, http.StatusForbidden, "live chat requires an allowlisted Telegram user")
		return
	}
	var body struct {
		SessionID int64             `json:"session_id"`
		Turns     []domain.LiveTurn `json:"turns"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxLiveTranscriptBytes)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.SessionID <= 0 || len(body.Turns) > maxLiveTurns {
		renderError(w, r, http.StatusBadRequest, "invalid transcript")
		return
	}
	if !validLiveTurns(body.Turns) {
		renderError(w, r, http.StatusBadRequest, "invalid transcript")
		return
	}
	found, err := h.liveSessions.SaveLiveTranscript(r.Context(), userID, body.SessionID, body.Turns)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to save live transcript", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to save transcript")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "unknown live session")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleAdminLiveSessions lists recent conversations with the prompt each ran
// under, as plain JSON for reading and for pasting into a prompt review.
func (h *Handler) handleAdminLiveSessions(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAdmin(w, r); !ok {
		return
	}
	sessions, err := h.liveSessions.RecentLiveSessions(r.Context(), adminLiveSessionLimit)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list live sessions", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to list live sessions")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(sessions); err != nil {
		slog.WarnContext(r.Context(), "failed to encode live sessions", "error", err)
	}
}

// mint asks the Gemini API for a one-session token locked to this endpoint's
// model and audio responses, so a leaked token cannot select another model.
func (e *liveEndpoint) mint(ctx context.Context, expire, newSessionExpire time.Time) (string, error) {
	body, err := json.Marshal(map[string]any{
		"uses":                 1,
		"expireTime":           expire.UTC().Format(time.RFC3339),
		"newSessionExpireTime": newSessionExpire.UTC().Format(time.RFC3339),
		"fieldMask":            "model,generationConfig.responseModalities",
		"bidiGenerateContentSetup": map[string]any{
			"model":            "models/" + e.model,
			"generationConfig": map[string]any{"responseModalities": []string{"AUDIO"}},
		},
	})
	if err != nil {
		return "", fmt.Errorf("encode token request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.tokenURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", e.apiKey)

	resp, err := e.client.Do(req)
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
