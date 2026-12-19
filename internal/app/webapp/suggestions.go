package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// suggestionView answers an add or a dismiss: ID is the correction the
// suggestion became, 0 after a dismiss.
type suggestionView struct {
	ID int64
}

// handleSuggestionAdd turns a card an assistant suggested into a saved
// correction, so the sentence drill starts asking it. This is the learner's
// confirmation: an assistant can only suggest.
func (h *Handler) handleSuggestionAdd(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := h.suggestionRequest(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	s, found, err := h.cardSuggestions.TakeCardSuggestion(ctx, userID, id)
	if err != nil {
		slog.ErrorContext(ctx, "failed to take a card suggestion", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}
	c := s.Correction()
	c.Created = time.Now()
	saved, err := h.corrections.SaveCorrection(ctx, userID, c)
	if err != nil {
		slog.ErrorContext(ctx, "failed to save a suggested card", "error", err)
		// Put the suggestion back, so the learner can try again.
		if _, _, err := h.cardSuggestions.SuggestCard(ctx, userID, s); err != nil {
			slog.ErrorContext(ctx, "failed to restore a card suggestion", "error", err)
		}
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := h.render(w, r, "suggestion", suggestionView{ID: saved.ID}); err != nil {
		slog.WarnContext(ctx, "failed to render an added suggestion", "error", err)
	}
}

// handleSuggestionDismiss drops a suggestion without drilling it.
func (h *Handler) handleSuggestionDismiss(w http.ResponseWriter, r *http.Request) {
	userID, id, ok := h.suggestionRequest(w, r)
	if !ok {
		return
	}
	_, found, err := h.cardSuggestions.TakeCardSuggestion(r.Context(), userID, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to dismiss a card suggestion", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}
	if err := h.render(w, r, "suggestion", suggestionView{}); err != nil {
		slog.WarnContext(r.Context(), "failed to render a dismissed suggestion", "error", err)
	}
}

func (h *Handler) suggestionRequest(w http.ResponseWriter, r *http.Request) (userID, id int64, ok bool) {
	userID, ok = h.requireAuth(w, r)
	if !ok {
		return 0, 0, false
	}
	id, err := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	if err != nil {
		renderError(w, r, http.StatusBadRequest, "bad id")
		return 0, 0, false
	}
	return userID, id, true
}

// reviewSuggestionView is one card an assistant suggested, waiting in the
// mistakes notebook for the learner to add or dismiss.
type reviewSuggestionView struct {
	ID     int64
	Source string
	Said   string
	JA     string
	ZH     string
	Note   string
}

func suggestionViews(suggestions []domain.CardSuggestion) []reviewSuggestionView {
	out := make([]reviewSuggestionView, 0, len(suggestions))
	for _, s := range suggestions {
		out = append(out, reviewSuggestionView{ID: s.ID, Source: s.Source, Said: s.Said, JA: s.Target, ZH: s.Meaning, Note: s.Note})
	}
	return out
}
