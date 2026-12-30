package japanese

import (
	"context"
	"errors"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type stubCourseHost struct {
	webpart.Host
	course course.Course
	err    error
}

func (h stubCourseHost) Courses(context.Context, int64) ([]course.Course, error) {
	return []course.Course{h.course}, h.err
}

func (h stubCourseHost) Course(_ context.Context, _, id int64) (course.Course, bool, error) {
	return h.course, id == h.course.ID, h.err
}

func textbookHost(words ...domain.Word) host {
	return host{
		stubCourseHost{course: course.Course{ID: 3, Lessons: []course.Lesson{
			{Number: 1, Entries: []course.Entry{{Word: "私", Reading: "わたし", ItemKey: "私\tわたし"}}},
			{Number: 2, Entries: []course.Entry{{Word: "田中", Reading: "たなか", Meaning: "人名"}}},
		}}},
		domain.NewCatalog(words, nil, nil, nil, nil),
	}
}

func TestAWordTheListGainedIsNoLongerTheLearnersOwn(t *testing.T) {
	watashi, tanaka := domain.Word{Kanji: "私", Kana: "わたし"}, domain.Word{Kanji: "田中", Kana: "たなか"}
	for _, tt := range []struct {
		name  string
		words []domain.Word
		want  int
	}{
		{"not listed", []domain.Word{watashi}, 1},
		{"listed", []domain.Word{watashi, tanaka}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := textbookHost(tt.words...)
			own, err := h.OwnWords(t.Context(), 7)
			if err != nil || len(own) != tt.want {
				t.Errorf("own words = %+v, %v, want %d", own, err, tt.want)
			}
			if w, ok := h.FindWord(t.Context(), 7, tanaka.ItemKey()); !ok || w.Kana != "たなか" {
				t.Errorf("FindWord = %+v, %v, want 田中", w, ok)
			}
		})
	}
}

func TestCourseFilterKeepsTheLessonsWords(t *testing.T) {
	watashi, tanaka := domain.Word{Kanji: "私", Kana: "わたし"}, domain.Word{Kanji: "田中", Kana: "たなか"}
	h := textbookHost(watashi)
	pool := []domain.Word{watashi, tanaka, {Kanji: "水", Kana: "みず"}}
	for _, tt := range []struct {
		name  string
		scope webpart.CourseScope
		want  int
	}{
		{"up to lesson 2", webpart.CourseScope{Course: 3, Lesson: 2}, 2},
		{"lesson 2 alone", webpart.CourseScope{Course: 3, Lesson: 2, Only: true}, 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			filter, found, err := h.CourseFilter(t.Context(), 7, tt.scope, nil)
			if err != nil || !found {
				t.Fatalf("CourseFilter found = %v, %v", found, err)
			}
			if got := filter(pool); len(got) != tt.want {
				t.Errorf("filter kept %+v, want %d words", got, tt.want)
			}
		})
	}
	if _, found, err := h.CourseFilter(t.Context(), 7, webpart.CourseScope{Course: 9}, nil); found || err != nil {
		t.Errorf("an unknown course: found = %v, %v", found, err)
	}
	broken := host{stubCourseHost{err: errors.New("database is locked")}, h.catalog}
	if _, _, err := broken.CourseFilter(t.Context(), 7, webpart.CourseScope{}, nil); err == nil {
		t.Error("a failed read gave a filter")
	}
}
