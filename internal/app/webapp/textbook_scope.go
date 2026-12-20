package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// textbookScope returns the scope of the learner's focused textbook series;
// ok is false when the focus is a word list or the learner has no textbook.
func (h *Handler) textbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool) {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return progress.TextbookScope{}, false
	}
	return progress.ScopeFor(series), true
}

// textbooks resolves the learner's textbooks and home focus. It is built on
// each call from the stores the handler holds, which tests swap in place.
func (h *Handler) textbooks() *progress.Textbooks {
	return progress.NewTextbooks(h.courses, h.preferences)
}

// focusedSeries returns the textbook series that is the learner's home
// focus; ok is false when the focus is a word list, the learner has no
// textbook or it cannot be read.
func (h *Handler) focusedSeries(ctx context.Context, userID int64) (domain.CourseSeries, bool) {
	series, ok, err := h.textbooks().FocusedSeries(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for the focused textbook", "error", err)
		return domain.CourseSeries{}, false
	}
	return series, ok
}
