package webapp

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func shadowKey(a reading.Article, i int) string {
	return fmt.Sprintf("%s:%s:%d", a.ID, a.Revision, i)
}

func (h *Handler) shadowDue(r *http.Request, userID int64, feed reading.Feed, now time.Time) (map[string][]int, error) {
	rows, err := h.scheduler.ShadowDue(r.Context(), userID, now)
	if err != nil {
		return nil, err
	}
	due := make(map[string]bool, len(rows))
	for _, row := range rows {
		due[row.ItemKey] = true
	}
	result := map[string][]int{}
	for _, a := range feed.Articles {
		for i := range a.Sentences {
			if due[shadowKey(a, i)] {
				result[a.ID] = append(result[a.ID], i)
			}
		}
	}
	return result, nil
}

func (h *Handler) handleShadow(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	i, err := strconv.Atoi(r.PostFormValue("sentence"))
	rating := r.PostFormValue("rating")
	id := r.PostFormValue("attempt")
	if err != nil || i < 0 || len(id) < 8 || len(id) > 80 || (rating != "again" && rating != "hard" && rating != "good") {
		renderError(w, r, http.StatusBadRequest, "invalid shadow rating")
		return
	}
	feed, err := h.shadowFeed(r.Context(), userID, r.PostFormValue("article"))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load the article of a shadowing rating", "error", err)
	}
	if err != nil || h.scheduler == nil {
		renderError(w, r, http.StatusServiceUnavailable, "shadowing unavailable")
		return
	}
	for _, a := range feed.Articles {
		if a.ID != r.PostFormValue("article") || a.Revision != r.PostFormValue("revision") || i >= len(a.Sentences) {
			continue
		}
		now := h.learnerNow(r, userID, time.Now())
		attempt := study.AnswerAttempt{ID: "shadow:" + id, Picked: rating}
		if err := h.scheduler.RecordAnswer(r.Context(), userID, domain.ItemShadow, "repeat", shadowKey(a, i), rating != "again", study.InputSpoken, now, attempt); err != nil {
			if renderAnswerConflict(w, r, err) {
				return
			}
			slog.ErrorContext(r.Context(), "failed to record a shadowing rating", "error", err)
			renderError(w, r, http.StatusInternalServerError, "failed to save answer")
			return
		}
		if err := h.render(w, r, "shadow_saved", nil); err != nil {
			slog.ErrorContext(r.Context(), "failed to render a shadowing rating", "error", err)
			renderError(w, r, http.StatusInternalServerError, "failed to render rating")
		}
		return
	}
	renderError(w, r, http.StatusConflict, "unknown or changed sentence")
}
