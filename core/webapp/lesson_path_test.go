package webapp

import (
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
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
	set := func(keys ...string) map[string]struct{} {
		out := map[string]struct{}{}
		for _, key := range keys {
			out[key] = struct{}{}
		}
		return out
	}
	const cat, dog, bird, fish, cow = "ねこ\tねこ", "いぬ\tいぬ", "とり\tとり", "さかな\tさかな", "うし\tうし"
	tests := []struct {
		name     string
		course   course.Course
		progress progress.Words
		day      learningDay
		rolePlay bool
		want     []lessonStepView
	}{
		{
			name:     "counts today's new words and answered sentences, and makes role-play optional",
			course:   oneLesson(words(5), examples),
			progress: progress.Words{Introduced: set(cat, dog, bird)},
			day: learningDay{
				newLeft:       3,
				newWords:      set(cat),
				answeredWords: map[string]float64{cat: 1, dog: 1, bird: 1},
				answered: map[study.ItemKind]map[string]bool{
					domain.ItemVocab:    {cat: true, dog: true},
					domain.ItemSentence: {"ねこです。": true},
				},
				rolePlayLines: 2,
			},
			rolePlay: true,
			want: []lessonStepView{
				{Kind: "words", Count: 1, Goal: 3},
				{Kind: "sentences", Count: 1, Goal: 2},
				{Kind: "rolePlay", Count: 2, Goal: 3, Optional: true},
			},
		},
		{
			name:     "stops new words at the room today has",
			course:   oneLesson(words(5), nil),
			progress: progress.Words{Introduced: set(cat)},
			day:      learningDay{newLeft: 2, newWords: set(cat), answeredWords: map[string]float64{cat: 1}, answered: map[study.ItemKind]map[string]bool{domain.ItemVocab: {cat: true}}},
			want:     []lessonStepView{{Kind: "words", Count: 1, Goal: 3}},
		},
		{
			name:     "keeps a word that was shown but not answered",
			course:   oneLesson(words(5), nil),
			progress: progress.Words{Introduced: set(cat, dog, bird, fish, cow)},
			day:      learningDay{answeredWords: map[string]float64{cat: 1, dog: 1, bird: 1, fish: 1}},
			want:     []lessonStepView{{Kind: "words", Count: 0, Goal: 1}},
		},
		{
			name:     "asks for no word when every one is met or known",
			course:   oneLesson(words(5), nil),
			progress: progress.Words{Introduced: set(cat, dog, bird, fish), Marks: map[string]string{cow: domain.MarkKnown}},
			day:      learningDay{newLeft: 5, answeredWords: map[string]float64{cat: 1, dog: 1, bird: 1, fish: 1}},
			want:     []lessonStepView{},
		},
		{
			name:   "leaves out drills the lesson has too little for",
			course: oneLesson(words(3), examples[:3]),
			day:    learningDay{newLeft: 5},
			want:   nil,
		},
		{
			name:   "asks for every word of a short lesson",
			course: oneLesson(words(4), nil),
			day:    learningDay{newLeft: 5},
			want:   []lessonStepView{{Kind: "words", Count: 0, Goal: 4}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.day.now = time.Now()
			got := h.lessonPath(t.Context(), 0, h.itemsIn(tt.course), 1, tt.progress, &tt.day, false, tt.rolePlay)
			got = slices.DeleteFunc(got, func(s lessonStepView) bool { return s.Kind == "grammar" || s.Kind == "order" })
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("lessonPath = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func todaysStep(t *testing.T, h *Handler, kind string) lessonStepView {
	t.Helper()
	for _, step := range getHome(t, h).Tracks[0].Course.Today {
		if step.Kind == kind {
			return step
		}
	}
	return lessonStepView{}
}

func TestPlanStepAsksNewWordsUpToTheLimit(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	course := importTestCourse(t, h)
	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 3, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(course.Lessons[0].Entries))
	for _, e := range course.Lessons[0].Entries {
		keys = append(keys, e.Key)
	}
	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), keys[0])
	seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), keys[1])

	href := "/ui/quiz?kind=vocab&direction=kanji_to_reading&set=all&course=" + strconv.FormatInt(course.ID, 10) + "&lesson=1&scope=only&plan=1"
	ask := func() envelope[japanese.VocabQuizView] {
		return decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, href, nil))
	}
	answer := func(q japanese.VocabQuizView) {
		t.Helper()
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemVocab, string(q.Direction), q.Word.ItemKey(), true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 3 {
		if step := todaysStep(t, h, "words"); step.Count != i || step.Goal != 3 {
			t.Fatalf("words step = %+v, want %d of 3", step, i)
		}
		q := ask().Data
		if !q.First || !strings.Contains(q.NextHref, "&plan=1") {
			t.Fatalf("question %d = %q (first %v, next %q), want a new word and the plan kept", i+1, q.Word.Kanji, q.First, q.NextHref)
		}
		answer(q)
	}
	if step := todaysStep(t, h, "words"); step.Count != 3 || step.Goal != 3 {
		t.Fatalf("words step = %+v, want it done", step)
	}

	due := ask().Data
	if due.Word.ItemKey() != keys[0] {
		t.Fatalf("after the new words = %q, want the due word %q", due.Word.ItemKey(), keys[0])
	}
	answer(due)
	if got := ask(); got.View != "plan_unavailable" {
		t.Errorf("view = %q with nothing new or due, want plan_unavailable", got.View)
	}
	free := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, strings.TrimSuffix(href, "&plan=1"), nil))
	if !slices.Contains(keys, free.Data.Word.ItemKey()) {
		t.Errorf("free practice = %s %q, want it to go on with a lesson word that is not due", free.View, free.Data.Word.ItemKey())
	}
}

func TestPlanStepStartsSentencesBesideTheWordLimit(t *testing.T) {
	h, _, course := newEnglishLessons(t)
	if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 2, Timezone: "Asia/Taipei"}); err != nil {
		t.Fatal(err)
	}
	scope := "&direction=mixed&course=" + strconv.FormatInt(course.ID, 10) + "&lesson=1&scope=only&plan=1"
	drill := func(kind study.ItemKind) (key string) {
		t.Helper()
		got := decodeEnvelope[struct{ ItemKey, Direction string }](t, serve(t, h.handleQuiz, "/ui/quiz?kind="+string(kind)+scope, nil))
		if got.Data.ItemKey == "" {
			return ""
		}
		if err := h.scheduler.RecordAnswer(t.Context(), 0, kind, got.Data.Direction, got.Data.ItemKey, true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
		return got.Data.ItemKey
	}
	for _, step := range []struct {
		name string
		kind study.ItemKind
	}{{"words", domain.ItemLessonWord}, {"sentences", domain.ItemSentence}} {
		asked := map[string]bool{}
		for range 2 {
			asked[drill(step.kind)] = true
		}
		if len(asked) != 2 || asked[""] {
			t.Errorf("%s asked = %v, want two new ones", step.name, asked)
		}
		if again := drill(step.kind); again != "" {
			t.Errorf("%s step went on with %q, want nothing more today", step.name, again)
		}
		if got := todaysStep(t, h, step.name); got.Count != 2 || got.Goal != 2 {
			t.Errorf("%s step = %+v, want 2 of 2", step.name, got)
		}
	}
	if plan := getHome(t, h).Plan; plan.Introduced != 2 {
		t.Errorf("new items today = %d, want the two words only", plan.Introduced)
	}
}

func TestHomeCourseTrackCarriesTodaysLesson(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	course := importTestCourse(t, h)
	var keys []string
	for _, e := range course.Lessons[0].Entries {
		if e.Key != "" {
			keys = append(keys, e.Key)
		}
	}
	for _, key := range keys[:2] {
		if ok, err := store.IntroduceItem(t.Context(), 0, domain.ItemVocab, key, time.Now()); err != nil || !ok {
			t.Fatalf("introduce %q: allowed=%v, err=%v", key, ok, err)
		}
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemVocab, string(domain.WordKanjiReading), key, true, study.InputChoice, time.Now(), study.AnswerAttempt{}); err != nil {
			t.Fatal(err)
		}
	}
	home := getHome(t, h)
	c := home.Tracks[0].Course
	if c == nil || len(c.Today) == 0 || c.Today[0] != (lessonStepView{Kind: "words", Count: 2, Goal: len(keys)}) {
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
	if step.Kind != "words" || step.CatchUp == nil || *step.CatchUp != want || step.Goal != len(first) {
		t.Fatalf("words step = %+v, want it back on lesson 1 with %d words to meet", step, len(first))
	}

	for _, key := range first {
		seedLearnedProgress(t, store, domain.ItemVocab, string(domain.WordKanjiReading), key)
	}
	if steps := getHome(t, h).Tracks[0].Course.Today; steps == nil || slices.Contains(pathKinds(steps), "words") {
		t.Errorf("steps = %+v, want a plan without a words step once every word is met", steps)
	}
}
