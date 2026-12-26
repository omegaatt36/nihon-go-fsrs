package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// englishLessonsJSON has a word with no meaning, which no drill can ask, and a
// second lesson to move on to.
const englishLessonsJSON = `{"book":"Street English","lessons":[
 {"lesson":1,"title":"In town","words":[
  {"ja":"street","kana":"striːt","zh":"街道"},
  {"ja":"bridge","kana":"brɪdʒ","zh":"橋"},
  {"ja":"corner","kana":"ˈkɔːr.nɚ","zh":"轉角"},
  {"ja":"market","kana":"ˈmɑːr.kɪt","zh":"市場"},
  {"ja":"hmm"}],
  "examples":[
  {"ja":"The market is on this street.","zh":"市場在這條街上。"},
  {"ja":"Turn left at the corner.","zh":"在轉角左轉。"},
  {"ja":"We walked over the bridge.","zh":"我們走過了橋。"},
  {"ja":"I live near the market.","zh":"我住在市場附近。"}]},
 {"lesson":2,"title":"Weather","words":[
  {"ja":"rain","kana":"reɪn","zh":"雨"},
  {"ja":"wind","kana":"wɪnd","zh":"風"},
  {"ja":"cloud","kana":"klaʊd","zh":"雲"},
  {"ja":"snow","kana":"snoʊ","zh":"雪"}]}]}`

func newEnglishLessons(t *testing.T) (h *Handler, record func(key string, state fsrs.State), imported courseView) {
	t.Helper()
	h, store := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord, domain.ItemSentence)
	imported = decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {englishLessonsJSON}})).Data
	record = func(key string, state fsrs.State) {
		t.Helper()
		now := time.Now()
		next := study.Progress{ItemKind: domain.ItemLessonWord, ItemKey: key, Direction: domain.LessonWordRecall, State: state, LastSeen: now, DueAt: now.Add(24 * time.Hour), Correct: 1}
		if err := store.RecordAnswerOnce(t.Context(), study.Progress{}, next, true, study.InputChoice, true, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	return h, record, imported
}

func courseTrackOf(t *testing.T, h *Handler) courseTrackView {
	t.Helper()
	tracks := getHome(t, h).Tracks
	if len(tracks) != 1 || tracks[0].Course == nil {
		t.Fatalf("home tracks = %+v, want the course alone", tracks)
	}
	return *tracks[0].Course
}

// The pages that count a lesson's words count an English course's through the
// lesson word drill.
func TestEnglishCoursePagesCountLessonWords(t *testing.T) {
	h, record, imported := newEnglishLessons(t)
	if got := imported.Imported; got == nil || got.Entries != 9 || got.Matched != 8 || got.Own != 0 || got.Skipped != 1 {
		t.Errorf("import = %+v, want eight words to drill, none of them missing from a word list, and one skipped", got)
	}
	record("street", fsrs.Review)
	record("bridge", fsrs.Learning)

	track := courseTrackOf(t, h)
	if track.LessonTotal != 4 || track.LessonLearned != 1 || track.LessonLearning != 1 || track.Total != 8 || track.Learned != 1 {
		t.Errorf("home track = %+v, want 1 learned and 1 being learned of the lesson's 4 words, of 8 in the book", track)
	}
	if track.CanDo.Words != 4 || track.CanDo.Known != 1 {
		t.Errorf("can do = %+v, want 1 of 4 words", track.CanDo)
	}
	if track.Check == nil || !track.Check.Ready {
		t.Errorf("lesson check = %+v, want it ready", track.Check)
	}
	if len(track.Today) == 0 || track.Today[0].Kind != "words" || track.Today[0].Count != 2 || track.Today[0].Goal != 4 {
		t.Errorf("today's steps = %+v, want the lesson's words first with 2 of 4 answered", track.Today)
	}

	lesson := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+strconv.FormatInt(imported.ID, 10), nil)).Data.Lessons[0]
	if lesson.Matched != 4 || lesson.Learned != 1 {
		t.Errorf("course page lesson = %d drillable, %d learned, want 4 and 1", lesson.Matched, lesson.Learned)
	}
	if e := lesson.Entries[0]; e.Key != "street" || !e.Learned || e.Own {
		t.Errorf("first entry = %+v, want street learned, with no word list to be missing from", e)
	}
	if e := lesson.Entries[4]; e.Key != "" {
		t.Errorf("entry without a meaning drills under %q, want none", e.Key)
	}

	book := decodeEnvelope[coursesView](t, serve(t, h.handleCourses, "/ui/api/courses", nil)).Data.Courses[0]
	if book.Matched != 8 || book.Map[0].Words != 4 || book.Map[0].Known != 1 || book.Map[0].State != lessonStarted {
		t.Errorf("textbook = %+v, want 8 drillable words and lesson 1 started with 1 of 4", book)
	}
}

// Words answered in the lesson word drill move the round summary, the weekly
// figures and the milestones.
func TestEnglishLessonWordsCountAsLearnedWords(t *testing.T) {
	h, record, imported := newEnglishLessons(t)
	since := time.Now().Add(-time.Minute)
	words := []string{"street", "bridge", "corner", "market"}
	for _, word := range words {
		record(word, fsrs.Review)
	}
	for _, s := range imported.Lessons[0].Examples {
		if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemSentence, domain.SentenceCompose, s.JA, true, study.InputChoice, time.Now()); err != nil {
			t.Fatal(err)
		}
	}

	got := postSummary(t, h, "correct=4", "total=4", "kind=lesson_word", "round_started="+since.UTC().Format(time.RFC3339))
	if got.Gains == nil || got.Gains.Learned != 4 || !slices.Contains(got.Gains.Words, "corner") {
		t.Fatalf("gains = %+v, want the four words by name", got.Gains)
	}
	if len(got.Gains.Tracks) != 1 || got.Gains.Tracks[0].Added != 4 || got.Gains.Tracks[0].Total != 4 {
		t.Errorf("gains by focus = %+v, want all four words added to the lesson", got.Gains.Tracks)
	}
	stats := decodeEnvelope[statsView](t, serve(t, h.handleStats, "/ui/api/stats", nil)).Data
	if stats.Milestones == nil || stats.Milestones.Words != 4 {
		t.Errorf("milestones = %+v, want four learned words counted", stats.Milestones)
	}
	if len(stats.Weeks) == 0 || stats.Weeks[0].Learned != 4 {
		t.Errorf("weeks = %+v, want four words learned this week", stats.Weeks)
	}
}

// A lesson check asks an English lesson's words and sentences without showing
// one first, and passing it marks the lesson and offers the next.
func TestEnglishLessonCheckAsksLessonWords(t *testing.T) {
	h, _, imported := newEnglishLessons(t)
	id := strconv.FormatInt(imported.ID, 10)
	href, words := "/ui/api/quiz?kind=checkpoint&course="+id+"&lesson=1", 0
	for range domain.LessonCheckSize + 1 {
		got := decodeEnvelope[struct {
			ItemKey, Answer, NextHref string
			First                     bool
		}](t, serve(t, h.handleQuiz, href, nil))
		if got.View == "due_unavailable" {
			break
		}
		if got.View == "lesson_word_quiz" {
			words++
		}
		if got.Data.First {
			t.Errorf("the check shows %s %q before asking it", got.View, got.Data.ItemKey)
		}
		answer := url.Values{"kind": {strings.TrimSuffix(got.View, "_quiz")}, "key": {got.Data.ItemKey}, "picked": {got.Data.Answer}}
		if rec := serveStatus(h.handleAnswer, "/ui/api/answer", answer); rec.Code != http.StatusOK {
			t.Fatalf("answer to %s %q: status %d", got.View, got.Data.ItemKey, rec.Code)
		}
		href = got.Data.NextHref
	}
	if words != 4 {
		t.Fatalf("the check asked %d words, want the lesson's four", words)
	}

	next, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	form := next.Query()
	form.Set("correct", "0")
	form.Set("total", "0")
	got := decodeEnvelope[summaryView](t, serve(t, h.handleSummary, "/ui/summary", form)).Data
	if c := got.Check; c == nil || !c.Passed || c.Total != 6 || c.Next == nil || c.Next.Lesson != 2 {
		t.Fatalf("check result = %+v, want a pass over four words and two sentences, and lesson 2 next", c)
	}
	if len(got.Milestones) != 1 || got.Milestones[0].Kind != domain.MilestoneLesson || got.Milestones[0].Lesson != 1 {
		t.Errorf("milestones = %+v, want lesson 1 finished", got.Milestones)
	}
}

// Once the current lesson's words are all met, the words step goes back to the
// earlier lesson that still has some, as in the Japanese app.
func TestEnglishWordsStepCatchesUp(t *testing.T) {
	h, record, imported := newEnglishLessons(t)
	if _, err := h.courses.SetCurrentLesson(t.Context(), 0, imported.ID, 2); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"rain", "wind", "cloud", "snow", "street"} {
		record(word, fsrs.Learning)
	}
	step := courseTrackOf(t, h).Today[0]
	want := catchUpView{Course: imported.ID, Lesson: 1, Unmet: 3}
	if step.Kind != "words" || step.CatchUp == nil || *step.CatchUp != want || step.Count != 1 || step.Goal != 4 {
		t.Errorf("words step = %+v with catch-up %+v, want %+v and 1 of 4 answered", step, step.CatchUp, want)
	}
}

// Role-play in an English course is told the lesson's words and the ones the
// learner already met.
func TestEnglishRolePlayKeepsToTheLessonWords(t *testing.T) {
	h, record, imported := newEnglishLessons(t)
	record("rain", fsrs.Learning)
	v, _, found, err := h.rolePlayScope(t.Context(), 0, imported.ID)
	if err != nil || !found {
		t.Fatalf("rolePlayScope found = %v (err %v)", found, err)
	}
	if want := []string{"street", "bridge", "corner", "market"}; !slices.Equal(v.LessonWords, want) {
		t.Errorf("lesson words = %v, want %v", v.LessonWords, want)
	}
	if !slices.Equal(v.KnownWords, []string{"rain"}) {
		t.Errorf("known words = %v, want rain", v.KnownWords)
	}
}

// The browser opens a lesson's words in the drill the server names.
func TestBootstrapNamesTheCourseWordDrill(t *testing.T) {
	japanese, _ := newTestHandlerWithStore(t)
	english, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence, domain.ItemLessonWord)
	sentences, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemSentence)
	for _, tt := range []struct {
		name string
		h    *Handler
		want []study.ItemKind
	}{
		{"Japanese", japanese, []study.ItemKind{domain.ItemVocab}},
		{"English", english, []study.ItemKind{domain.ItemLessonWord}},
		{"no word drill", sentences, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.h.handleBootstrap(rec, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
			var got []study.ItemKind
			for _, d := range decodeEnvelope[struct{ Drills []offeredDrillView }](t, rec).Data.Drills {
				if d.CourseWords {
					got = append(got, d.Kind)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("course word drills = %v, want %v", got, tt.want)
			}
		})
	}
}
