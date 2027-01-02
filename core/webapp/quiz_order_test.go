package webapp

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestOrderQuizRoundTrip(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	for range 10 {
		got := decodeEnvelope[orderQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=order&course="+id+"&lesson=2&scope=only", nil))
		q := got.Data
		if got.View != "order_quiz" || q.Lesson != 2 || q.Prompt == "" || q.ItemKey != q.Answer || q.Direction != domain.OrderArrange {
			t.Fatalf("question = %+v (view %q), want a lesson 2 sentence", q, got.View)
		}
		if len(q.Options) < 3 || strings.Join(q.Options, "") == q.Answer {
			t.Fatalf("chunks %q, want at least three out of order", q.Options)
		}
		post := func(picked string) orderAnswerView {
			form := url.Values{"kind": {"order"}, "key": {q.ItemKey}, "picked": {picked}}
			return decodeEnvelope[orderAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data
		}
		res := post(q.Answer)
		if !res.Correct || res.Speech != q.Answer || strings.Join(res.Chunks, "") != q.Answer || res.Prompt != q.Prompt {
			t.Fatalf("result = %+v, want a correct answer with the sentence's chunks", res)
		}
		if wrong := post(strings.Join(q.Options, "")); wrong.Correct || wrong.Answer != q.Answer {
			t.Errorf("shuffled order scored %+v", wrong)
		}
	}
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"order"}, "key": {"どこにもない。"}, "picked": {"どこにもない。"}}); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown sentence status = %d, want 400", rec.Code)
	}
}

func TestOrderQuizFollowsTheReachedLesson(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	serve(t, h.handleCourseCurrent, "/ui/api/course/current", url.Values{"id": {id}, "lesson": {"2"}})
	for range 15 {
		q := decodeEnvelope[orderQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=order", nil)).Data
		if q.Lesson > 2 {
			t.Fatalf("asked lesson %d past the reached lesson 2", q.Lesson)
		}
	}
	const key = "私は友達に写真をもらいました。"
	q := decodeEnvelope[orderQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=order&focus="+url.QueryEscape(key), nil)).Data
	if q.ItemKey != key || q.Lesson != 3 {
		t.Errorf("focus question = %+v", q)
	}
	if href := h.reviewRetryHref(domain.ItemOrder, key, domain.OrderArrange, false); !strings.Contains(href, "kind=order") || !strings.Contains(href, "focus=") {
		t.Errorf("retry href = %q", href)
	}
}

func TestOrderCountsOnTheCoursePage(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	id := importSampleCourse(t, h)
	c := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data
	for _, l := range c.Lessons {
		if l.Orders == 0 || l.Orders > len(l.Examples) {
			t.Errorf("lesson %d counts %d word-order sentences of %d", l.Number, l.Orders, len(l.Examples))
		}
	}
}

func TestOrderDueQueueAndHomeCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	importSampleCourse(t, h)
	now := time.Now()
	const key = "私は昨日たまごとお肉を食べませんでした。"
	seedProgressDue(t, store, domain.ItemOrder, domain.OrderArrange, key, now.Add(-time.Hour))
	seedProgressDue(t, store, domain.ItemOrder, domain.OrderArrange, "消えた文です。", now.Add(-2*time.Hour))
	got := decodeEnvelope[orderQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "order_quiz" || got.Data.ItemKey != key || !got.Data.FromDueQueue {
		t.Fatalf("due question = %+v (view %q), want the due sentence, skipping the unknown one", got.Data, got.View)
	}
	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	if !slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemOrder && c.Title == "排語序" }) {
		t.Errorf("home cards %+v, want the word-order drill", home.Cards)
	}
}

func TestOrderAnswerAudio(t *testing.T) {
	const withClip = "私は昨日たまごとお肉を食べませんでした。"
	const withoutClip = "私は友達に写真をもらいました。"
	h, _ := newTestHandlerWithAudio(t, map[string]domain.AudioManifestItem{
		domain.AudioExampleID(withClip): {
			Kind: "example", Text: withClip,
			File: "examples/order1.mp3", Rev: "o001",
			TextSHA256: domain.SHA256Hex(withClip),
		},
	})
	importSampleCourse(t, h)

	tests := []struct {
		name      string
		key       string
		wantAudio string
	}{
		{name: "order sentence with manifest clip", key: withClip, wantAudio: "examples/order1.mp3?v=o001"},
		{name: "order sentence without manifest clip", key: withoutClip, wantAudio: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := decodeEnvelope[orderAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"order"}, "key": {tc.key}, "picked": {tc.key}})).Data
			if res.Audio != tc.wantAudio || res.Speech != tc.key {
				t.Errorf("got (Audio=%q, Speech=%q), want (%q, %q)", res.Audio, res.Speech, tc.wantAudio, tc.key)
			}
		})
	}
}

func TestOrderQuizInALanguageWithSpaces(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindSentence, drill.KindOrder)
	id := importEnglishCourse(t, h)
	q := decodeEnvelope[orderQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=order&course="+id+"&lesson=1", nil)).Data
	if q.Joiner != " " || !q.First || len(q.Options) < 3 || strings.Join(q.Options, " ") == q.Answer {
		t.Fatalf("question = %+v, want the words of an English sentence out of order", q)
	}
	if got := strings.Fields(q.Answer); !slices.Equal(slices.Sorted(slices.Values(q.Options)), slices.Sorted(slices.Values(got))) {
		t.Errorf("pieces %q, want the words %q", q.Options, got)
	}
	res := decodeEnvelope[orderAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", url.Values{"kind": {"order"}, "key": {q.ItemKey}, "picked": {q.Answer}})).Data
	if !res.Correct || res.Speech != q.Answer {
		t.Errorf("result = %+v, want the sentence scored correct", res)
	}
	if _, found, err := store.Get(t.Context(), 0, drill.KindOrder, drill.OrderArrange, q.Answer); err != nil || !found {
		t.Errorf("progress for %q: found = %v (err %v)", q.Answer, found, err)
	}
	if got := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data.Lessons[0]; got.Orders != len(got.Examples) {
		t.Errorf("the course page counts %d word-order sentences of %d", got.Orders, len(got.Examples))
	}
}

func TestOrderStaysOffWhereItIsNotOffered(t *testing.T) {
	h, _ := newTestHandlerTeaching(t, &englishForMandarin, drill.KindSentence)
	id := importEnglishCourse(t, h)
	if got := decodeEnvelope[courseView](t, serve(t, h.handleCourse, "/ui/api/course?id="+id, nil)).Data.Lessons[0]; got.Orders != 0 {
		t.Errorf("the course page counts %d word-order sentences without the drill", got.Orders)
	}
}
