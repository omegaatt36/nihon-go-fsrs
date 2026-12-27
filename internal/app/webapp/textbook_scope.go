package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

func (h *Handler) textbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool) {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return progress.TextbookScope{}, false
	}
	return progress.ScopeFor(series), true
}

func (h *Handler) textbooks() *progress.Textbooks {
	return progress.NewTextbooks(h.courses, h.preferences)
}

func (h *Handler) focusedSeries(ctx context.Context, userID int64) (course.Series, bool) {
	series, ok, err := h.textbooks().FocusedSeries(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for the focused textbook", "error", err)
		return course.Series{}, false
	}
	return series, ok
}
