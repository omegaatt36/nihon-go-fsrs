package webapp

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// restingCardView is one card the learner kept missing, out of the queue
// until BackOn.
type restingCardView struct {
	Kind      study.ItemKind
	Direction string
	Key       string
	Label     string
	Wrong     int
	// BackOn is the learner-local day 'YYYY-MM-DD' the card comes back.
	BackOn string
}

// restingCards lists the resting cards of the drills in kinds, the ones that
// come back first leading.
func (h *Handler) restingCards(r *http.Request, userID int64, kinds []study.ItemKind, now time.Time) []restingCardView {
	cards, err := h.scheduler.RestingCards(r.Context(), userID, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load resting cards", "error", err)
		return nil
	}
	offered := make(map[study.ItemKind]bool, len(kinds))
	for _, kind := range kinds {
		offered[kind] = true
	}
	var out []restingCardView
	for _, p := range cards {
		if !offered[p.ItemKind] {
			continue
		}
		out = append(out, restingCardView{
			Kind:      p.ItemKind,
			Direction: p.Direction,
			Key:       p.ItemKey,
			Label:     h.localReviewLabel(r, p.ItemKind, p.ItemKey),
			Wrong:     p.Wrong,
			BackOn:    p.RestedUntil.In(now.Location()).Format(time.DateOnly),
		})
	}
	return out
}

// withoutResting leaves the resting cards out of a practice round.
func withoutResting(items []practice.DueItem, resting []study.Progress) []practice.DueItem {
	if len(resting) == 0 {
		return items
	}
	skip := make(map[practice.DueItem]bool, len(resting))
	for _, p := range resting {
		skip[practice.DueItem{Kind: p.ItemKind, Direction: p.Direction, ItemKey: p.ItemKey}] = true
	}
	kept := make([]practice.DueItem, 0, len(items))
	for _, item := range items {
		if !skip[item] {
			kept = append(kept, item)
		}
	}
	return kept
}

// handleRestEnd brings a resting card back to today's reviews and answers with
// the refreshed mistakes notebook. Ending a rest that is already over changes
// nothing, so a repeated request is harmless.
func (h *Handler) handleRestEnd(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	kind := study.ItemKind(r.PostFormValue("kind"))
	key := r.PostFormValue("key")
	if _, ok := h.drills[kind]; !ok || key == "" {
		renderError(w, r, http.StatusBadRequest, "bad card")
		return
	}
	if _, err := h.scheduler.EndRest(r.Context(), userID, kind, r.PostFormValue("direction"), key, time.Now()); err != nil {
		slog.ErrorContext(r.Context(), "failed to end a rest", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	h.handleReview(w, r)
}
