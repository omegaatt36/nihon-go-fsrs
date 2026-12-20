package webapp

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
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
