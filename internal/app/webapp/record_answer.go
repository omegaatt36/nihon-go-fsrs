package webapp

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func renderAnswerConflict(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, study.ErrAnswerConflict) {
		return false
	}
	renderUserError(w, r, http.StatusConflict, localeText(r, "A different answer was already saved for this attempt.", "這次作答已儲存另一個答案。"))
	return true
}

// recordAnswer persists an answer the caller graded against a catalog item, so
// a forged key never reaches the progress table.
//
// An in-round retry (retry=1) is graded but never written: the item was missed
// moments ago, and answering it again within a minute would end its relearning
// step early and graduate it straight back to review.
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
	if err := h.scheduler.RecordAnswer(ctx, userID, kind, direction, key, correct, mode, time.Now(), study.AnswerAttempt{ID: requestID, Picked: r.PostFormValue("picked")}); err != nil {
		if renderAnswerConflict(w, r, err) {
			return false
		}
		slog.WarnContext(ctx, "failed to record progress", "error", err, "kind", kind, "item_key", key)
		renderError(w, r, http.StatusServiceUnavailable, "failed to save answer")
		return false
	}
	return true
}

// noteMistake keeps a wrong first answer for the mistake coach. An in-round
// retry or an answer without a request ID is not kept, and a failure only
// logs, since the answer itself is already saved.
func (h *Handler) noteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string) {
	requestID := r.PostFormValue("request_id")
	if h.mistakes == nil || requestID == "" || r.PostFormValue("retry") == "1" || expected == "" {
		return
	}
	m := domain.MistakeRecord{Kind: kind, Key: key, Direction: direction, Expected: expected, Picked: r.PostFormValue("picked"), At: time.Now()}
	if err := h.mistakes.SaveMistake(r.Context(), userID, requestID, m); err != nil {
		slog.WarnContext(r.Context(), "failed to keep a mistake", "error", err, "kind", kind)
	}
}
