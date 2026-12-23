package progress

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestScopeForPreservesFirstTeachingOrderThroughCurrentLesson(t *testing.T) {
	series := course.Series{Active: 1, Volumes: []course.Course{
		{Lessons: []course.Lesson{{Number: 1, VerbForms: []string{string(domain.FormMasu)}, Entries: []course.Entry{{Word: "食べる", ItemKey: "eat"}}}}},
		{CurrentLesson: 1, Lessons: []course.Lesson{
			{Number: 1, VerbForms: []string{string(domain.FormTe), string(domain.FormMasu)}, Entries: []course.Entry{{Word: "山"}}},
			{Number: 2, VerbForms: []string{string(domain.FormPassive)}, Entries: []course.Entry{{Word: "飲む", ItemKey: "drink"}}},
		}},
	}}
	got := ScopeFor(series)
	if !slices.Equal(got.VerbForms, []domain.VerbForm{domain.FormMasu, domain.FormTe}) || len(got.AdjForms) != 0 {
		t.Fatalf("forms: %v, %v", got.VerbForms, got.AdjForms)
	}
	if len(got.Words) != 1 || !got.Words["eat"] || len(got.Kanji) != 2 || !got.Kanji["食"] || !got.Kanji["山"] {
		t.Fatalf("words: %v, kanji: %v", got.Words, got.Kanji)
	}
}
