package progress

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// TextbookScope includes reached words and keeps forms in first teaching order.
type TextbookScope struct {
	Words     map[string]bool
	Kanji     map[string]bool
	VerbForms []domain.VerbForm
	AdjForms  []domain.AdjForm
	// A series with no annotations for a drill leaves its form choice unrestricted.
	VerbFormsPending bool
	AdjFormsPending  bool
}

// ScopeFor collects the words, kanji and conjugation forms that series has
// taught up to the learner's position.
func ScopeFor(series course.Series) TextbookScope {
	scope := TextbookScope{Words: map[string]bool{}, Kanji: map[string]bool{}}
	for _, r := range series.ReachedLessons() {
		l := r.Lesson
		for _, e := range l.Entries {
			if e.ItemKey != "" {
				scope.Words[e.ItemKey] = true
			}
			for _, r := range e.Word {
				if c := string(r); domain.IsKanjiChar(c) {
					scope.Kanji[c] = true
				}
			}
		}
		scope.VerbForms = appendNew(scope.VerbForms, l.VerbForms...)
		scope.AdjForms = appendNew(scope.AdjForms, l.AdjForms...)
	}
	if len(scope.VerbForms) == 0 || len(scope.AdjForms) == 0 {
		for _, book := range series.Volumes[series.Active:] {
			for _, lesson := range book.Lessons {
				if len(scope.VerbForms) == 0 && len(lesson.VerbForms) != 0 {
					scope.VerbFormsPending = true
				}
				if len(scope.AdjForms) == 0 && len(lesson.AdjForms) != 0 {
					scope.AdjFormsPending = true
				}
			}
		}
	}
	return scope
}

func appendNew[F ~string](list []F, names ...string) []F {
	for _, name := range names {
		if form := F(name); !slices.Contains(list, form) {
			list = append(list, form)
		}
	}
	return list
}
