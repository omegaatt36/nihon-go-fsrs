package webapp

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
)

func (h *Handler) reachedWords(ctx context.Context, userID int64) map[string]bool {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return nil
	}
	words := map[string]bool{}
	for _, r := range series.ReachedLessons() {
		for _, e := range r.Lesson.Entries {
			if e.ItemKey != "" {
				words[e.ItemKey] = true
			}
		}
	}
	return words
}

func (h *Handler) textbooks() *progress.Textbooks {
	return progress.NewTextbooks(h.courses, h.focusedTrack)
}

func (h *Handler) focusedTrack(ctx context.Context, userID int64) string {
	if h.preferences == nil {
		return ""
	}
	prefs, found, err := h.preferences.LearnerPreferences(ctx, userID)
	if err != nil || !found {
		return ""
	}
	var p struct {
		Focus string `json:"focus"`
	}
	if json.Unmarshal(prefs.Prefs, &p) != nil {
		return ""
	}
	return p.Focus
}

func (h *Handler) focusedSeries(ctx context.Context, userID int64) (course.Series, bool) {
	series, ok, err := h.textbooks().FocusedSeries(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for the focused textbook", "error", err)
		return course.Series{}, false
	}
	return series, ok
}
