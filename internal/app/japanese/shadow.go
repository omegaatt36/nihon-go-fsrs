package japanese

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func shadowKey(a reading.Article, i int) string {
	return fmt.Sprintf("%s:%s:%d", a.ID, a.Revision, i)
}

func (rd readingPages) shadowDueKeys(ctx context.Context, userID int64, now time.Time) (map[string]bool, error) {
	rows, err := rd.Scheduler().ShadowDue(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	due := make(map[string]bool, len(rows))
	for _, row := range rows {
		due[row.ItemKey] = true
	}
	return due, nil
}

func (rd readingPages) shadowDue(ctx context.Context, userID int64, feed reading.Feed, now time.Time) (map[string][]int, error) {
	due, err := rd.shadowDueKeys(ctx, userID, now)
	if err != nil {
		return nil, err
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

func (rd readingPages) rate(w http.ResponseWriter, r *http.Request, userID int64) {
	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	i, err := strconv.Atoi(r.PostFormValue("sentence"))
	rating := r.PostFormValue("rating")
	id := r.PostFormValue("attempt")
	if err != nil || i < 0 || len(id) < 8 || len(id) > 80 || (rating != "again" && rating != "hard" && rating != "good") {
		webpart.RenderError(w, r, http.StatusBadRequest, "invalid shadow rating")
		return
	}
	feed, err := rd.shadowFeed(r.Context(), userID, r.PostFormValue("article"))
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load the article of a shadowing rating", "error", err)
	}
	if err != nil || rd.Scheduler() == nil {
		webpart.RenderError(w, r, http.StatusServiceUnavailable, "shadowing unavailable")
		return
	}
	for _, a := range feed.Articles {
		if a.ID != r.PostFormValue("article") || a.Revision != r.PostFormValue("revision") || i >= len(a.Sentences) {
			continue
		}
		now := rd.LocalTime(r.Context(), userID, time.Now())
		attempt := study.AnswerAttempt{ID: "shadow:" + id, Picked: rating}
		if err := rd.Scheduler().RecordAnswer(r.Context(), userID, domain.ItemShadow, "repeat", shadowKey(a, i), rating != "again", study.InputSpoken, now, attempt); err != nil {
			if webpart.RenderAnswerConflict(w, r, err) {
				return
			}
			slog.ErrorContext(r.Context(), "failed to record a shadowing rating", "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "failed to save answer")
			return
		}
		if err := rd.Render(w, r, "shadow_saved", nil); err != nil {
			slog.ErrorContext(r.Context(), "failed to render a shadowing rating", "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "failed to render rating")
		}
		return
	}
	webpart.RenderError(w, r, http.StatusConflict, "unknown or changed sentence")
}
