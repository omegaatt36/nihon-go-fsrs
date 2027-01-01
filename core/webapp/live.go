package webapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type liveTokenResponse struct {
	SessionID         int64     `json:"session_id"`
	Review            bool      `json:"review"`
	Token             string    `json:"token"`
	Model             string    `json:"model"`
	SystemInstruction string    `json:"system_instruction"`
	ExpiresAt         time.Time `json:"expires_at"`
}

func (h *Handler) liveAllowed(ctx context.Context, userID int64) bool {
	return h.devMode || userID > 0 && (h.isAdmin(userID) || h.access.Rights(ctx, userID).AI)
}

func (h *Handler) handleLivePage(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.aiAvailable(r.Context(), userID, ai.Live) {
		renderError(w, r, http.StatusForbidden, "voice chat is not available to this account")
		return
	}
	plans := h.liveMissions(r.Context(), userID, h.learnerNow(r, userID, time.Now()))
	selected := r.URL.Query().Get("mission")
	if _, ok := roleplay.FindScenario(h.scenes, selected); !ok {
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
	if !h.aiAvailable(r.Context(), userID, ai.Live) {
		renderError(w, r, http.StatusForbidden, "voice chat is not available to this account")
		return
	}

	mission := r.URL.Query().Get("mission")
	scene, found := roleplay.FindScenario(h.scenes, mission)
	if mission != "" && !found {
		renderError(w, r, http.StatusBadRequest, "unknown speaking mission")
		return
	}

	now := time.Now()
	localNow := h.learnerNow(r, userID, now)
	reservation, err := h.ai.ReserveLive(r.Context(), ai.Call{UserID: userID, Now: localNow}, h.isAdmin(userID))
	if err != nil {
		h.renderAIError(w, r, ai.Live, err)
		return
	}
	defer reservation.Close()
	var digest practice.Digest
	var pattern string
	if found {
		for _, plan := range h.liveMissions(r.Context(), userID, localNow) {
			if plan.ID == mission {
				digest.Items = plan.Items()
				pattern = plan.Pattern
				break
			}
		}
	} else {
		var due map[study.ItemKind]int
		if due, err = h.dueCounts(r.Context(), userID, localNow); err == nil {
			digest, err = h.digesterFor(r.Context(), userID).Today(r.Context(), userID, localNow, due)
		}
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to build study digest", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to load today's progress")
		return
	}

	token, err := reservation.Mint(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to mint live token", "error", err)
		renderError(w, r, http.StatusBadGateway, "failed to start live session")
		return
	}
	var instruction string
	if found {
		instruction = live.MissionPrefix + scene.ID + "\n" + missionInstruction(h.tutor(r).LiveMission(scene), digest, h.wordKind)
		if pattern != "" {
			instruction += "\nInvite the learner to use this pattern naturally: " + pattern
		}
	} else {
		instruction = liveCoachInstruction(h.tutor(r).LiveCoach, digest, webpart.RequestLocale(r), h.drillTitle(webpart.RequestLocale(r)))
	}
	var sessionID int64
	if h.liveSessions != nil {
		sessionID, err = h.liveSessions.StartLiveSession(r.Context(), userID, now, token.Model, instruction)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to record live session", "error", err)
		}
	}
	if sessionID > 0 && h.liveReviews != nil {
		if err := h.liveReviews.SaveLiveItems(r.Context(), userID, sessionID, liveItems(digest, h.wordKind)); err != nil {
			slog.WarnContext(r.Context(), "failed to record live items", "error", err)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(liveTokenResponse{
		SessionID:         sessionID,
		Review:            sessionID > 0 && h.liveReviews != nil,
		Token:             token.Token,
		Model:             "models/" + token.Model,
		SystemInstruction: instruction,
		ExpiresAt:         token.ExpiresAt,
	}); err != nil {
		slog.WarnContext(r.Context(), "failed to encode live token response", "error", err)
	}
}

const (
	maxLiveTranscriptBytes = 256 << 10
	maxLiveTurns           = 2000
	adminLiveSessionLimit  = 50
)

func (h *Handler) handleLiveTranscript(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if !h.liveAllowed(r.Context(), userID) {
		renderError(w, r, http.StatusForbidden, "voice chat is not available to this account")
		return
	}
	var body struct {
		SessionID int64       `json:"session_id"`
		Turns     []live.Turn `json:"turns"`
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

func digestOptions(o practice.DigestOptions, scenes []roleplay.Scenario) practice.DigestOptions {
	for _, scene := range scenes {
		o.Scenes = append(o.Scenes, scene.ID)
	}
	return o
}

func (h *Handler) digesterFor(ctx context.Context, userID int64) *practice.Digester {
	if h.courseDigest == nil {
		return h.digester
	}
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load the course words for the study log", "error", err)
		return h.digester
	}
	o := *h.courseDigest
	for _, c := range courses {
		if len(c.Lessons) == 0 {
			continue
		}
		for _, w := range c.Words(c.Lessons[len(c.Lessons)-1].Number, false) {
			o.Words = append(o.Words, practice.Word{Key: w.ItemKey(), Text: w.Text, Spelling: w.Text, Meaning: w.Meaning})
		}
	}
	return practice.NewDigester(h.scheduler, o)
}

func (h *Handler) liveMissions(ctx context.Context, userID int64, now time.Time) []practice.Mission {
	return h.digesterFor(ctx, userID).MissionsFor(ctx, userID, now, h.reachedWords(ctx, userID))
}
