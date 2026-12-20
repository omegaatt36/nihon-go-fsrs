package progress

import (
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// TextbookScope includes only reached lessons. Forms keep their first teaching order.
type TextbookScope struct {
	Words     map[string]bool
	Kanji     map[string]bool
	VerbForms []domain.VerbForm
	AdjForms  []domain.AdjForm
}

// ScopeFor collects the words, kanji and conjugation forms that series has
// taught up to the learner's position.
func ScopeFor(series domain.CourseSeries) TextbookScope {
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
	return scope
}

func appendNew[T comparable](list []T, items ...T) []T {
	for _, item := range items {
		if !slices.Contains(list, item) {
			list = append(list, item)
		}
	}
	return list
}
