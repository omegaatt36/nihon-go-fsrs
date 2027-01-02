package webapp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func askLessonCloze(t *testing.T, h *Handler, query string) lessonClozeQuizView {
	t.Helper()
	got := decodeEnvelope[lessonClozeQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=lesson_cloze"+query, nil))
	if got.View != "lesson_cloze_quiz" {
		t.Fatalf("view = %q, want a lesson fill-in question", got.View)
	}
	return got.Data
}

func lessonClozeForm(q lessonClozeQuizView, picked string) url.Values {
	return url.Values{"kind": {"lesson_cloze"}, "key": {q.ItemKey}, "prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}, "picked": {picked}}
}

func TestLessonClozeRoundTrip(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindLessonCloze)
	id := importEnglishCourse(t, h)
	q := askLessonCloze(t, h, "&course="+id+"&lesson=1&scope=only")
	if !q.First || q.Speech != q.Answer || q.Reading == "" || q.Meaning == "" || q.Lesson != 1 || len(q.Options) != 4 || !slices.Contains(q.Options, q.Answer) {
		t.Fatalf("question = %+v, want a new word taught first and four options", q)
	}
	text := q.Sentence.Prefix + q.Answer + q.Sentence.Suffix
	if q.Sentence.Answer != q.Answer || q.Sentence.Translation == "" || q.Prompt != q.Sentence.Translation || !strings.Contains(englishCourseJSON, text) {
		t.Fatalf("sentence = %+v, want one of the course", q.Sentence)
	}

	wrong := q.Options[slices.IndexFunc(q.Options, func(o string) bool { return o != q.Answer })]
	post := func(picked string) lessonClozeAnswerView {
		return decodeEnvelope[lessonClozeAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", lessonClozeForm(q, picked))).Data
	}
	if res := post(wrong); res.Correct || res.Answer != q.Answer || res.Speech != text || res.Title != q.Speech || res.Meaning != q.Meaning {
		t.Errorf("wrong answer = %+v, want a miss with the sentence and its word", res)
	}
	if res := post(q.Answer); !res.Correct {
		t.Errorf("right answer = %+v, want it scored correct", res)
	}
	if p, found, err := store.Get(t.Context(), 0, drill.KindLessonCloze, drill.LessonClozeFill, q.ItemKey); err != nil || !found || p.Wrong != 1 {
		t.Errorf("progress = %+v, found = %v (err %v), want the miss kept under the word", p, found, err)
	}
	if again := askLessonCloze(t, h, "&focus="+url.QueryEscape(q.ItemKey)); again.ItemKey != q.ItemKey || again.First {
		t.Errorf("focus question = %+v, want the same word without teaching it again", again)
	}
	if href := h.reviewRetryHref(drill.KindLessonCloze, q.ItemKey, drill.LessonClozeFill, false); href != "/ui/quiz?kind=lesson_cloze&focus="+url.QueryEscape(q.ItemKey) {
		t.Errorf("retry href = %q", href)
	}
	for name, form := range map[string]url.Values{
		"unknown word":     {"key": {"nobody"}, "prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}},
		"unknown sentence": {"key": {q.ItemKey}, "prefix": {"Not in the course "}},
	} {
		form.Set("kind", "lesson_cloze")
		if rec := serveStatus(h.handleAnswer, "/ui/api/answer", form); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, rec.Code)
		}
	}
}

func TestLessonClozeDoesNotTeachAWordMetBefore(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindLessonCloze)
	importEnglishCourse(t, h)
	q := askLessonCloze(t, h, "")
	serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"lesson_word"}, "key": {q.ItemKey}, "picked": {q.Speech}})
	if got := askLessonCloze(t, h, "&focus="+url.QueryEscape(q.ItemKey)); got.First {
		t.Errorf("question = %+v, want no lesson for a word the learner has answered", got)
	}
}

func TestLessonClozeReportsAFailedProgressRead(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindLessonCloze)
	importEnglishCourse(t, h)
	h.scheduler = practice.NewScheduler(stubProgressReads{Store: store, seenErr: errStubRead}, drill.CoursePolicy())
	wantUnavailable(t, h, "/ui/quiz?kind=lesson_cloze")
}

func TestLessonClozeInTheDueQueue(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindLessonCloze)
	importEnglishCourse(t, h)
	q := askLessonCloze(t, h, "")
	seedDueProgress(t, store, drill.KindLessonCloze, drill.LessonClozeFill, q.ItemKey)
	got := decodeEnvelope[lessonClozeQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=due", nil))
	if got.View != "lesson_cloze_quiz" || got.Data.ItemKey != q.ItemKey || !got.Data.FromDueQueue || got.Data.First {
		t.Fatalf("due question = %s %+v, want the word to fill in again", got.View, got.Data)
	}
	form := lessonClozeForm(got.Data, got.Data.Answer)
	form.Set("due", "1")
	if res := decodeEnvelope[lessonClozeAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data; !res.Correct || !strings.Contains(res.NextHref, "kind=due") {
		t.Errorf("result = %+v, want the queue to go on", res)
	}
}

func TestLessonClozeIsAnExtraStepOfTheLesson(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindLessonCloze)
	importEnglishCourse(t, h)
	courses, err := h.loadCourses(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	steps := h.lessonPath(t.Context(), 0, h.itemsIn(courses[0]), 1, progress.Words{}, &learningDay{now: time.Now(), newLeft: 5}, false, false)
	if i := slices.IndexFunc(steps, func(s lessonStepView) bool { return s.Kind == "cloze" }); i < 0 || steps[i].Goal != 3 || !steps[i].Optional {
		t.Errorf("steps = %+v, want an extra one with three words to fill in", steps)
	}
	var asked []string
	for _, item := range h.pickLessonCheck(1, h.itemsIn(courses[0]), 1, func(string) bool { return true }) {
		if item.Kind == drill.KindLessonCloze {
			asked = append(asked, item.ItemKey)
		}
	}
	if len(asked) != 1 {
		t.Errorf("the lesson check asks %q, want one word to fill in", asked)
	}
}

func TestLessonClozeInTheCourse(t *testing.T) {
	for _, tt := range []struct {
		name  string
		kinds []study.ItemKind
		want  int
	}{
		{"offered", []study.ItemKind{drill.KindLessonWord, drill.KindLessonCloze}, 4},
		{"not offered", []study.ItemKind{drill.KindLessonWord}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerTeaching(t, &englishForMandarin, tt.kinds...)
			id := importEnglishCourse(t, h)
			rec := serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)
			var page struct {
				Data struct{ Lessons []map[string]json.RawMessage }
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if _, sent := page.Data.Lessons[0]["Clozes"]; sent != (tt.want > 0) {
				t.Errorf("the course page sends the count: %v", sent)
			}
			if got := decodeEnvelope[courseView](t, rec).Data.Lessons[0].Clozes; got != tt.want {
				t.Errorf("the course page counts %d words to fill in, want %d", got, tt.want)
			}
		})
	}
}
