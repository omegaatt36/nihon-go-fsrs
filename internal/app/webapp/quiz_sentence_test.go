package webapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const testSentenceCourseJSON = `{"book":"例句課本","lessons":[
 {"lesson":1,"words":[],"examples":[
  {"ja":"私は学生です。","zh":"我是學生。"},
  {"ja":"私は学生ではありません。","zh":"我不是學生。"},
  {"ja":"陳さんは先生です。","zh":"陳先生是老師。"},
  {"ja":"陳さんは先生ですか。","zh":"陳先生是老師嗎？"}]},
 {"lesson":2,"words":[],"examples":[
  {"ja":"これは本です。","zh":"這是書。"},
  {"ja":"それは辞書です。","zh":"那是字典。"}]}]}`

func importSentenceCourse(t *testing.T, h *Handler) int64 {
	t.Helper()
	got := decodeEnvelope[courseView](t, serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {testSentenceCourseJSON}}))
	if got.View != "course" {
		t.Fatalf("view = %q, want course", got.View)
	}
	return got.Data.ID
}

func TestSentenceQuizRoundTrip(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	id := strconv.FormatInt(importSentenceCourse(t, h), 10)
	lesson1 := []string{"私は学生です。", "私は学生ではありません。", "陳さんは先生です。", "陳さんは先生ですか。"}

	for range 6 {
		got := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=sentence&course="+id+"&lesson=1", nil))
		q := got.Data
		if got.View != "sentence_quiz" || !slices.Contains(lesson1, q.ItemKey) || q.Answer != q.ItemKey || q.Lesson != 1 {
			t.Fatalf("question = %+v (view %q), want a lesson 1 sentence", q, got.View)
		}
		if len(q.Options) != 4 || !slices.Contains(q.Options, q.Answer) || q.Direction != domain.SentenceCompose {
			t.Fatalf("options = %v, want four with the answer", q.Options)
		}
		if !strings.Contains(q.NextHref, "kind=sentence&course="+id+"&lesson=1") {
			t.Errorf("NextHref = %q, want the course scope kept", q.NextHref)
		}
		res := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"sentence"}, "key": {q.ItemKey}, "picked": {q.Answer}, "direction": {q.Direction}}))
		if res.View != "sentence_result" || !res.Data.Correct || res.Data.Speech != q.Answer || res.Data.Prompt != q.Prompt {
			t.Fatalf("result = %+v, want a correct answer that speaks the sentence", res.Data)
		}
	}
	rows, err := store.ItemProgress(context.Background(), 0, domain.ItemSentence, lesson1[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) > 0 && rows[0].Direction != domain.SentenceCompose {
		t.Errorf("progress = %+v, want the zh_ja direction", rows)
	}

	wrong := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"sentence"}, "key": {lesson1[1]}, "picked": {lesson1[0]}}))
	if wrong.Data.Correct {
		t.Error("a different sentence scored correct")
	}
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"sentence"}, "key": {"どこにもない文。"}, "picked": {"x"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown sentence status = %d, want 400", rec.Code)
	}
}

func TestSentenceQuizOnlyLessonAndFocus(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := strconv.FormatInt(importSentenceCourse(t, h), 10)
	for range 6 {
		q := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=sentence&course="+id+"&lesson=2&scope=only", nil)).Data
		if q.Lesson != 2 {
			t.Fatalf("lesson 2 only asked %q from lesson %d", q.ItemKey, q.Lesson)
		}
	}
	// Focus reaches a lesson past the one the learner reached, so review links keep working.
	q := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=sentence&focus="+url.QueryEscape("それは辞書です。"), nil)).Data
	if q.ItemKey != "それは辞書です。" || q.Prompt != "那是字典。" {
		t.Errorf("focus question = %+v", q)
	}
	if rec := serveStatus(h.handleQuiz, "/ui/api/quiz?kind=sentence&course=999&lesson=1", nil); rec.Code != http.StatusNotFound {
		t.Errorf("unknown course status = %d, want 404", rec.Code)
	}
}

func TestSentenceDueQueueAndHomeCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	importSentenceCourse(t, h)
	now := time.Now()
	seedProgressDue(t, store, domain.ItemSentence, domain.SentenceCompose, "陳さんは先生ですか。", now.Add(-time.Hour))
	seedProgressDue(t, store, domain.ItemSentence, domain.SentenceCompose, "削除された文。", now.Add(-2*time.Hour))

	got := decodeEnvelope[sentenceQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "sentence_quiz" || got.Data.ItemKey != "陳さんは先生ですか。" || !got.Data.FromDueQueue || !strings.Contains(got.Data.NextHref, "kind=due") {
		t.Fatalf("due question = %+v (view %q), want the due sentence, skipping the one no course holds", got.Data, got.View)
	}
	only := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&only=vocab", nil))
	if only.View != "due_unavailable" {
		t.Errorf("only=vocab view = %q, want due_unavailable", only.View)
	}

	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	idx := slices.IndexFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemSentence })
	if idx < 0 {
		t.Fatalf("home cards %+v, want the sentence drill", home.Cards)
	}
	if c := home.Cards[idx]; c.Title != "課本句子" {
		t.Errorf("card = %+v", c)
	}
}

func TestSentenceHomeCardNeedsFourSentences(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	importTestCourse(t, h)
	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	if slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemSentence }) {
		t.Error("sentence card shown for a course with one sentence")
	}
}

func TestSentenceAnswerAudio(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	importSentenceCourse(t, h)
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioExampleID("私は学生です。"): {
			Kind: "example", Text: "私は学生です。",
			File: "examples/sent1.mp3", Rev: "s001",
			TextSHA256: domain.SHA256Hex("私は学生です。"),
		},
	})

	tests := []struct {
		name      string
		key       string
		wantAudio string
	}{
		{name: "sentence with manifest clip", key: "私は学生です。", wantAudio: "examples/sent1.mp3?v=s001"},
		{name: "sentence without manifest clip", key: "これは本です。", wantAudio: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"sentence"}, "key": {tc.key}, "picked": {tc.key}})).Data
			if res.Audio != tc.wantAudio || res.Speech != tc.key {
				t.Errorf("got (Audio=%q, Speech=%q), want (%q, %q)", res.Audio, res.Speech, tc.wantAudio, tc.key)
			}
		})
	}
}
