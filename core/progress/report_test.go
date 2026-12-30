package progress

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	testWords    study.ItemKind = "words"
	testLetters  study.ItemKind = "letters"
	testSpeaking study.ItemKind = "speaking"
)

var testNow = time.Date(2026, 3, 4, 20, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))

func newTestReporter(t *testing.T, schedule stubSchedule, courses ...course.Course) *Reporter {
	t.Helper()
	r, err := NewReporter(ReporterParams{
		Schedule: schedule, Textbooks: NewTextbooks(stubCourses{courses: courses}, nil),
		Words:     CourseWords{Kind: testWords, Key: func(e course.Entry) string { return e.ItemKey }},
		SelfRated: map[study.ItemKind]bool{testSpeaking: true},
	})
	if err != nil {
		t.Fatalf("NewReporter: %v", err)
	}
	return r
}

func TestNewReporterNeedsItsParts(t *testing.T) {
	if _, err := NewReporter(ReporterParams{}); err == nil {
		t.Error("NewReporter without a schedule = nil error, want an error")
	}
	if _, err := NewReporter(ReporterParams{Schedule: stubSchedule{}, Textbooks: NewTextbooks(nil, nil)}); err == nil {
		t.Error("NewReporter without a key for the textbooks' words = nil error, want an error")
	}
}

func TestToday(t *testing.T) {
	schedule := stubSchedule{
		due:    map[study.ItemKind]int{testWords: 4, testLetters: 0, testSpeaking: 2},
		streak: 3,
		plan:   study.DailyPlan{NewLimit: 10, ExtraToday: 5, Introduced: 6},
		answers: []study.AnswerRecord{
			{ItemKind: testWords, Correct: true},
			{ItemKind: testWords, Correct: false},
			{ItemKind: testSpeaking, Correct: true, InputMode: study.InputSpoken},
		},
	}
	got, err := newTestReporter(t, schedule).Today(context.Background(), 7, testNow)
	if err != nil {
		t.Fatalf("Today: %v", err)
	}
	want := Today{
		Day: "2026-03-04", Due: map[study.ItemKind]int{testWords: 4}, TotalDue: 4, SelfRatedDue: map[study.ItemKind]int{testSpeaking: 2},
		Streak: 3, Answered: 3, Correct: 2, NewLimit: 10, ExtraToday: 5, Introduced: 6,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Today = %+v, want %+v", got, want)
	}
}

func TestPosition(t *testing.T) {
	book := textbook(1, "Primer 1", 2,
		[]string{"一\tいち", "二\tに"},
		[]string{"三\tさん", "四\tよん", "五\tご"},
		[]string{"六\tろく"},
	)
	schedule := stubSchedule{
		learned:    map[string]struct{}{"三\tさん": {}},
		introduced: map[string]struct{}{"三\tさん": {}, "四\tよん": {}, "一\tいち": {}},
		marks:      map[string]string{"六\tろく": study.MarkKnown},
	}
	got, ok, err := newTestReporter(t, schedule, book).Position(context.Background(), 7)
	if err != nil || !ok {
		t.Fatalf("Position = %v, %v; want a position", ok, err)
	}
	want := Position{
		Series: "Primer", Volume: 1, Volumes: 1, Course: "Primer 1",
		Lesson: 2, LessonTitle: "Lesson B", Lessons: 3,
		LessonWords: WordCounts{Total: 3, Learned: 1, Learning: 1, Unseen: 1},
		SeriesWords: WordCounts{Total: 6, Learned: 2, Learning: 2, Unseen: 2},
		FirstUnmet:  &LessonRef{Course: "Primer 1", Volume: 1, Lesson: 1, Title: "Lesson A", Unmet: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Position = %+v\nwant %+v", got, want)
	}
}

func TestPositionWithoutTextbook(t *testing.T) {
	_, ok, err := newTestReporter(t, stubSchedule{}).Position(context.Background(), 7)
	if err != nil || ok {
		t.Errorf("Position = %v, %v; want none", ok, err)
	}
}

type stubDescriber struct{}

func (stubDescriber) Describe(_ study.ItemKind, key string) (text, meaning string, ok bool) {
	if key == "水\tみず" {
		return "水（みず）", "water", true
	}
	return "", "", false
}

func TestWeakMergesDirectionsAndDescribesKeys(t *testing.T) {
	schedule := stubSchedule{missed: []study.Progress{
		{ItemKind: testWords, ItemKey: "水\tみず", Direction: "ja-en", Correct: 1, Wrong: 4},
		{ItemKind: testWords, ItemKey: "先生\tせんせい", Correct: 2, Wrong: 3},
		{ItemKind: testWords, ItemKey: "水\tみず", Direction: "en-ja", Correct: 2, Wrong: 1},
		{ItemKind: testWords, ItemKey: "パン\tパン", Wrong: 2},
	}}
	r, err := NewReporter(ReporterParams{Schedule: schedule, Describer: stubDescriber{}})
	if err != nil {
		t.Fatalf("NewReporter: %v", err)
	}
	got, err := r.Weak(context.Background(), 7, testWords, 10)
	if err != nil {
		t.Fatalf("Weak: %v", err)
	}
	want := []Item{
		{Kind: testWords, Text: "水（みず）", Meaning: "water", Correct: 3, Wrong: 5},
		{Kind: testWords, Text: "先生\tせんせい", Correct: 2, Wrong: 3},
		{Kind: testWords, Text: "パン\tパン", Wrong: 2},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Weak = %+v\nwant %+v", got, want)
	}
}

func TestPositionReportsAMarkReadError(t *testing.T) {
	want := errors.New("disk gone")
	_, _, err := newTestReporter(t, stubSchedule{marksErr: want}, textbook(1, "Primer 1", 1, []string{"a"})).Position(t.Context(), 7)
	if !errors.Is(err, want) {
		t.Errorf("Position error = %v, want %v", err, want)
	}
}
