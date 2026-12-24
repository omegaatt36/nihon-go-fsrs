package webapp

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// importSampleCourse imports the sample textbook course with grammar notes and
// sets the learner at lesson 3.
func importSampleCourse(t *testing.T, h *Handler) string {
	t.Helper()
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testutil.SampleCourseJSON()}}))
	if got.View != "course" {
		t.Fatalf("view = %q, want course", got.View)
	}
	id := strconv.FormatInt(got.Data.ID, 10)
	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {id}, "lesson": {"3"}})
	return id
}

// Lesson 2 has それは何ですか。 and then あれは何ですか。, both 那是什麼？,
// which blank to one frame. The drill asks only the first, takes either blank
// for it, and grades a wrong pick against the first, the one it asked.
func TestGrammarAnswerSharedFrame(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	importSampleCourse(t, h)
	post := func(picked, zh string) japanese.GrammarAnswerView {
		form := url.Values{"kind": {"grammar"}, "key": {"sample-02-kore"}, "prefix": {""}, "suffix": {"は何ですか。"}, "zh": {zh}, "picked": {picked}}
		return decodeEnvelope[japanese.GrammarAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data
	}
	for _, picked := range []string{"それ", "あれ"} {
		if res := post(picked, "那是什麼？"); !res.Correct || res.Answer != picked || res.Speech != picked+"は何ですか。" {
			t.Errorf("picked %q: %+v, want a right answer shown with its own sentence", picked, res)
		}
	}
	if res := post("これ", "那是什麼？"); res.Correct || res.Answer != "それ" {
		t.Errorf("wrong pick: %+v, want a miss against それ", res)
	}
	for range 30 {
		q := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar&focus=sample-02-kore", nil)).Data
		if q.Sentence.Prefix+q.Answer+q.Sentence.Suffix == "あれは何ですか。" {
			t.Fatal("asked the repeated frame あれは何ですか。")
		}
	}
}

func TestGrammarQuizRoundTrip(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	for range 10 {
		got := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar&course="+id+"&lesson=2&scope=only", nil))
		q := got.Data
		if got.View != "grammar_quiz" || q.Lesson != 2 || !strings.HasPrefix(q.ItemKey, "sample-02-") || q.Title == "" {
			t.Fatalf("question = %+v (view %q), want a lesson 2 grammar point", q, got.View)
		}
		if len(q.Options) != 4 || !slices.Contains(q.Options, q.Answer) || q.Sentence.Answer != q.Answer || q.Sentence.Translation == "" {
			t.Fatalf("question = %+v, want four options, the answer and a translation", q)
		}
		if q.Prompt != q.Sentence.Prefix+"（　）"+q.Sentence.Suffix {
			t.Errorf("prompt %q does not blank the sentence", q.Prompt)
		}
		post := func(picked string) japanese.GrammarAnswerView {
			form := url.Values{"kind": {"grammar"}, "key": {q.ItemKey}, "prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}, "zh": {q.Sentence.Translation}, "picked": {picked}}
			return decodeEnvelope[japanese.GrammarAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data
		}
		res := post(q.Answer)
		if !res.Correct || res.Note == "" || res.Speech != q.Sentence.Prefix+q.Answer+q.Sentence.Suffix {
			t.Fatalf("result = %+v, want a correct answer with the note and the whole sentence", res)
		}
		for _, o := range q.Options {
			if o != q.Answer {
				if wrong := post(o); wrong.Correct || wrong.Answer != q.Answer {
					t.Errorf("wrong pick %q: %+v", o, wrong)
				}
				break
			}
		}
	}
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"grammar"}, "key": {"nope"}, "picked": {"は"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown point status = %d, want 400", rec.Code)
	}
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"grammar"}, "key": {"sample-01-wa"}, "prefix": {"どこにもない"}, "picked": {"は"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown sentence status = %d, want 400", rec.Code)
	}
}

func TestGrammarQuizFollowsTheReachedLesson(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {id}, "lesson": {"2"}})
	for range 15 {
		q := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar", nil)).Data
		if q.Lesson > 2 {
			t.Fatalf("asked lesson %d past the reached lesson 2", q.Lesson)
		}
	}
	// Focus reaches past the current lesson, so review links keep working.
	q := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar&focus=sample-03-koko", nil)).Data
	if q.ItemKey != "sample-03-koko" {
		t.Errorf("focus question = %+v", q)
	}
	if href := h.reviewRetryHref(domain.ItemGrammar, "sample-03-koko", domain.GrammarFill, false); !strings.Contains(href, "kind=grammar") || !strings.Contains(href, "focus=sample-03-koko") {
		t.Errorf("retry href = %q", href)
	}
	if label := h.reviewLabel(domain.ItemGrammar, "sample-03-koko"); !strings.HasPrefix(label, "第 3 課：") {
		t.Errorf("review label = %q", label)
	}
}

func TestGrammarNotesOnTheCoursePage(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	c := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data
	if len(c.Lessons) == 0 || len(c.Lessons[0].Grammar) == 0 {
		t.Fatalf("lesson 1 has no grammar notes: %+v", c.Lessons)
	}
	g := c.Lessons[0].Grammar[0]
	if g.Key != "sample-01-wa" || g.Note == "" || g.Pattern == "" || len(g.Examples) < 2 {
		t.Errorf("first note = %+v", g)
	}
}

func TestGrammarDueQueueAndHomeCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	importSampleCourse(t, h)
	now := time.Now()
	seedProgressDue(t, store, domain.ItemGrammar, domain.GrammarFill, "sample-02-kore", now.Add(-time.Hour))
	seedProgressDue(t, store, domain.ItemGrammar, domain.GrammarFill, "removed-point", now.Add(-2*time.Hour))
	got := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "grammar_quiz" || got.Data.ItemKey != "sample-02-kore" || !got.Data.FromDueQueue {
		t.Fatalf("due question = %+v (view %q), want the due point, skipping the unknown one", got.Data, got.View)
	}
	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	if !slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemGrammar && c.Title == "文法" }) {
		t.Errorf("home cards %+v, want the grammar drill", home.Cards)
	}
}

func TestGrammarHomeCardNeedsAKnownTextbook(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	importSentenceCourse(t, h)
	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	if slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemGrammar }) {
		t.Error("grammar card shown for a textbook without notes")
	}
}

func TestGrammarAudioOnCourseNotesAndQuizResults(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。",
			File: "examples/watashi.mp3", Rev: "ex01",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
		domain.AudioGrammarID("sample-02-kore", 0): {
			Kind: "grammar", Text: "それは何ですか。",
			File: "grammar/kore0.mp3", Rev: "gr01",
			TextSHA256: domain.SHA256Hex("それは何ですか。"),
		},
		domain.AudioGrammarID("sample-01-dewa", 0): {
			Kind: "grammar", Text: "古いテキスト",
			File: "grammar/stale.mp3", Rev: "gr99",
			TextSHA256: domain.SHA256Hex("古いテキスト"),
		},
	})

	id := importSampleCourse(t, h)
	course := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data
	waNote := course.Lessons[0].Grammar[0]
	if waNote.Examples[0].Audio != "examples/watashi.mp3?v=ex01" || waNote.Examples[1].Audio != "" {
		t.Errorf("grammar note examples audio = (%q, %q)", waNote.Examples[0].Audio, waNote.Examples[1].Audio)
	}

	tests := []struct {
		name      string
		form      url.Values
		wantAudio string
	}{
		{
			name:      "direct grammar clip match",
			form:      url.Values{"kind": {"grammar"}, "key": {"sample-02-kore"}, "prefix": {""}, "suffix": {"は何ですか。"}, "zh": {"那是什麼？"}, "picked": {"それ"}},
			wantAudio: "grammar/kore0.mp3?v=gr01",
		},
		{
			name:      "example clip fallback when point has no direct grammar clip",
			form:      url.Values{"kind": {"grammar"}, "key": {"sample-01-wa"}, "prefix": {"私"}, "suffix": {"学生です。"}, "zh": {"我是學生。"}, "picked": {"は"}},
			wantAudio: "examples/watashi.mp3?v=ex01",
		},
		{
			name:      "stale text_sha256 on grammar clip is rejected",
			form:      url.Values{"kind": {"grammar"}, "key": {"sample-01-dewa"}, "prefix": {"私は会社員"}, "suffix": {"。"}, "zh": {"我不是公司職員。"}, "picked": {"ではありません"}},
			wantAudio: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := decodeEnvelope[japanese.GrammarAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", tc.form)).Data
			if res.Audio != tc.wantAudio {
				t.Errorf("Audio = %q, want %q", res.Audio, tc.wantAudio)
			}
		})
	}
}
