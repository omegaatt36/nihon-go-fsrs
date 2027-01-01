package webapp

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

// why: an in-round retry (retry=1) is graded but never written; writing it would end the relearning step early and graduate the item straight back to review
func (h *Handler) recordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool {
	if r.PostFormValue("retry") == "1" {
		return true
	}
	ctx := r.Context()
	requestID := r.PostFormValue("request_id")
	if len(requestID) > 128 {
		renderError(w, r, http.StatusBadRequest, "invalid answer request ID")
		return false
	}
	attempt := study.AnswerAttempt{
		ID: requestID, Picked: r.PostFormValue("picked"),
		Untaught: correct && r.PostFormValue("due") != "" && h.scheduler.NeverAnswered(ctx, userID, kind, key),
	}
	if err := h.scheduler.RecordAnswer(ctx, userID, kind, direction, key, correct, mode, time.Now(), attempt); err != nil {
		if webpart.RenderAnswerConflict(w, r, err) {
			return false
		}
		slog.WarnContext(ctx, "failed to record progress", "error", err, "kind", kind, "item_key", key)
		renderError(w, r, http.StatusServiceUnavailable, "failed to save answer")
		return false
	}
	return true
}

func (h *Handler) noteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string) {
	requestID := r.PostFormValue("request_id")
	if h.mistakes == nil || requestID == "" || r.PostFormValue("retry") == "1" || expected == "" {
		return
	}
	m := learner.Mistake{Kind: kind, Key: key, Direction: direction, Expected: expected, Picked: r.PostFormValue("picked"), At: time.Now()}
	if err := h.mistakes.SaveMistake(r.Context(), userID, requestID, m); err != nil {
		slog.WarnContext(r.Context(), "failed to keep a mistake", "error", err, "kind", kind)
	}
}
