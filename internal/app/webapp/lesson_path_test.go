package webapp

import (
	"net/url"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func pathKinds(steps []lessonStepView) []string {
	kinds := make([]string, len(steps))
	for i, s := range steps {
		kinds[i] = s.Kind
	}
	return kinds
}

func TestLessonPath(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	words := func(n int) []course.Entry {
		all := []string{"ねこ", "いぬ", "とり", "さかな", "うし"}
		var out []course.Entry
		for _, w := range all[:n] {
			out = append(out, course.Entry{Word: w, Reading: w, Meaning: w})
		}
		return out
	}
	examples := []course.Example{{Target: "ねこです。", Meaning: "是貓。"}, {Target: "いぬです。", Meaning: "是狗。"}, {Target: "とりです。", Meaning: "是鳥。"}, {Target: "うしです。", Meaning: "是牛。"}}
	oneLesson := func(entries []course.Entry, ex []course.Example) course.Course {
		return course.Course{ID: 1, Title: "Sample", CurrentLesson: 1, Lessons: []course.Lesson{{Number: 1, Entries: entries, Examples: ex}}}
	}
	answered := &learningDay{
		answered: map[study.ItemKind]map[string]bool{
			domain.ItemVocab:    {"ねこ\tねこ": true, "いぬ\tいぬ": true, "ほか\tほか": true},
			domain.ItemSentence: {"ねこです。": true},
		},
		rolePlayLines: 2,
	}
	tests := []struct {
		name     string
		course   course.Course
		day      *learningDay
		rolePlay bool
		want     []lessonStepView
	}{
		{
			name:     "counts the lesson's items answered today",
			course:   oneLesson(words(5), examples),
			day:      answered,
			rolePlay: true,
			want:     []lessonStepView{{Kind: "words", Count: 2, Goal: 5}, {Kind: "sentences", Count: 1, Goal: 3}, {Kind: "rolePlay", Count: 2, Goal: 3}},
		},
		{
			name:   "leaves out drills the lesson has too little for",
			course: oneLesson(words(3), examples[:3]),
			day:    &learningDay{},
			want:   nil,
		},
		{
			name:   "asks for every word of a short lesson",
			course: oneLesson(words(4), nil),
			day:    &learningDay{},
			want:   []lessonStepView{{Kind: "words", Count: 0, Goal: 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []lessonStepView
			for _, s := range h.lessonPath(tt.course, 1, tt.day, tt.rolePlay) {
				// Grammar notes and word-order chunks come from the catalog; this
				// test pins the steps the sample lesson controls.
				if s.Kind != "grammar" && s.Kind != "order" {
					got = append(got, s)
				}
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lessonPath = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestHomeCourseTrackCarriesTodaysLesson(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	course := importTestCourse(t, h)
	var keys []string
	for _, e := range course.Lessons[0].Entries {
		if e.Key != "" {
			keys = append(keys, e.Key)
		}
	}
	for _, key := range keys[:2] {
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemVocab, string(domain.WordKanjiReading), key, true, study.InputChoice, time.Now(), study.AnswerAttempt{}); err != nil {
			t.Fatal(err)
		}
	}
	home := getHome(t, h)
	c := home.Tracks[0].Course
	if c == nil || len(c.Today) == 0 || c.Today[0] != (lessonStepView{Kind: "words", Count: 2, Goal: min(lessonWordGoal, len(keys))}) {
		t.Fatalf("course track = %+v, want today's word step with 2 answered", c)
	}
	if kinds := pathKinds(c.Today); kinds[len(kinds)-1] == "rolePlay" {
		t.Errorf("steps = %v, want no role-play step without Gemini", kinds)
	}
}

func TestRolePlayPageStartsWithTheNamedCourse(t *testing.T) {
	courses := []rolePlayCourseView{{ID: 1}, {ID: 2}, {ID: 3}}
	tests := []struct {
		name string
		id   int64
		want []int64
	}{
		{"moves the named course first", 3, []int64{3, 1, 2}},
		{"keeps the order for an unknown course", 9, []int64{1, 2, 3}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []int64
			for _, c := range courseFirst(append([]rolePlayCourseView{}, courses...), tt.id) {
				got = append(got, c.ID)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("courseFirst = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLessonPathCatchesUpOnEarlierLessons(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	course := importTestCourse(t, h)
	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {strconv.FormatInt(course.ID, 10)}, "lesson": {"2"}})
	keysOf := func(l courseLessonView) []string {
		var keys []string
		for _, e := range l.Entries {
			if e.Key != "" {
				keys = append(keys, e.Key)
			}
		}
		return keys
	}
	first, second := keysOf(course.Lessons[0]), keysOf(course.Lessons[1])

	if step := getHome(t, h).Tracks[0].Course.Today[0]; step.CatchUp != nil {
		t.Fatalf("words step = %+v, want lesson 2 while it has words to meet", step)
	}

	for _, key := range second {
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
	}
	step := getHome(t, h).Tracks[0].Course.Today[0]
	want := catchUpView{Course: course.ID, Lesson: 1, Unmet: len(first)}
	if step.Kind != "words" || step.CatchUp == nil || *step.CatchUp != want || step.Goal != min(lessonWordGoal, len(first)) {
		t.Fatalf("words step = %+v, want it back on lesson 1 with %d words to meet", step, len(first))
	}

	for _, key := range first {
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
	}
	if step := getHome(t, h).Tracks[0].Course.Today[0]; step.CatchUp != nil {
		t.Errorf("words step = %+v, want lesson 2 again once every word is met", step)
	}
}
