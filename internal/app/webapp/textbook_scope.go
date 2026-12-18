package webapp

import (
	"context"
	"log/slog"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// textbookScope is what a textbook series has taught up to the learner's
// position, which the kanji and conjugation drills keep to while the series
// is the home focus.
type textbookScope struct {
	// words holds the item keys of the reached lessons' words.
	words map[string]bool
	// kanji holds every kanji written in those words.
	kanji map[string]bool
	// verbForms and adjForms are the conjugations taught so far, in the order
	// they were taught; nil when the book names none.
	verbForms []domain.VerbForm
	adjForms  []domain.AdjForm
}

// textbookScope returns the scope of the learner's focused textbook series;
// ok is false when the focus is a word list or the learner has no textbook.
func (h *Handler) textbookScope(ctx context.Context, userID int64) (textbookScope, bool) {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return textbookScope{}, false
	}
	scope := textbookScope{words: map[string]bool{}, kanji: map[string]bool{}}
	for _, r := range series.ReachedLessons() {
		l := r.Lesson
		for _, e := range l.Entries {
			if e.ItemKey != "" {
				scope.words[e.ItemKey] = true
			}
			for _, r := range e.Word {
				if c := string(r); domain.IsKanjiChar(c) {
					scope.kanji[c] = true
				}
			}
		}
		scope.verbForms = appendNew(scope.verbForms, l.VerbForms...)
		scope.adjForms = appendNew(scope.adjForms, l.AdjForms...)
	}
	return scope, true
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

func appendNew[T comparable](list []T, items ...T) []T {
	for _, item := range items {
		if !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	return list
}

// keepForm returns form when the book has taught it or names no forms, and
// otherwise the form taught most recently.
func keepForm[F comparable](form F, taught []F) F {
	if len(taught) == 0 || slices.Contains(taught, form) {
		return form
	}
	return taught[len(taught)-1]
}

// scopedPick narrows the pool a picker chooses from to the items keep
// accepts, so a drill keeps to the textbook while distractors still come from
// the whole pool. A pool with none of them is left whole, so the drill still
// runs before the book has taught any.
func scopedPick[T any](keep func(T) bool, pick func([]T) int) func([]T) int {
	return func(pool []T) int {
		var index []int
		var kept []T
		for i, item := range pool {
			if keep(item) {
				index = append(index, i)
				kept = append(kept, item)
			}
		}
		if len(kept) == 0 {
			return pick(pool)
		}
		j := pick(kept)
		if j < 0 || j >= len(kept) {
			return -1
		}
		return index[j]
	}
}
