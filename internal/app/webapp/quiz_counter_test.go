package webapp

import (
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestCounterQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.CounterQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=counter&group=time", nil))
	if q.View != "counter_quiz" || q.Data.Group != domain.CounterTime || len(q.Data.Options) != 4 {
		t.Fatalf("question = %q %+v, want a four-choice counter_quiz in the time group", q.View, q.Data)
	}
	item, ok := domain.CounterByKey(q.Data.ItemKey)
	if !ok || item.Group != domain.CounterTime || q.Data.Prompt != item.Written {
		t.Fatalf("asked %q, want an item of the time group", q.Data.ItemKey)
	}
	if !strings.Contains(q.Data.NextHref, "group=time") {
		t.Errorf("next href %q, want the group kept", q.Data.NextHref)
	}

	post := func(key, picked string) japanese.CounterAnswerView {
		form := url.Values{"kind": {"counter"}, "group": {"time"}, "key": {key}, "picked": {picked}}
		return decodeEnvelope[japanese.CounterAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	if got := post(q.Data.ItemKey, q.Data.Answer); !got.Correct || got.Prompt != item.Written {
		t.Errorf("correct pick: %+v", got)
	}
	for _, o := range q.Data.Options {
		if o != q.Data.Answer {
			if got := post(q.Data.ItemKey, o); got.Correct || got.Answer != q.Data.Answer {
				t.Errorf("wrong pick %q: %+v", o, got)
			}
			break
		}
	}
	if got := post("8本", "はちほん"); !got.Correct || got.Answer != "はっぽん" {
		t.Errorf("second reading of 8本: %+v, want it scored correct", got)
	}
	bad := serveStatus(h.handleAnswer, "/ui/answer", url.Values{"kind": {"counter"}, "key": {"nope"}, "picked": {"x"}})
	if bad.Code != 400 {
		t.Errorf("unknown key status %d, want 400", bad.Code)
	}
}

func TestCounterQuizFocusAndRetry(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.CounterQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=counter&group=numbers&focus="+url.QueryEscape("6本"), nil))
	if q.Data.ItemKey != "6本" || q.Data.Answer != "ろっぽん" {
		t.Errorf("focus question = %+v, want 6本 even outside the chosen group", q.Data)
	}
	if href := h.reviewRetryHref(domain.ItemCounter, "6本", domain.CounterRead, false); !strings.Contains(href, "kind=counter") || !strings.Contains(href, "focus=6") {
		t.Errorf("retry href = %q", href)
	}
	if label := h.reviewLabel(domain.ItemCounter, "6本"); label != "6本（ろっぽん）" {
		t.Errorf("review label = %q", label)
	}
}

func TestCounterDueQueueAndHomeCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	seedProgressDue(t, store, domain.ItemCounter, domain.CounterRead, "4時", now.Add(-time.Hour))
	seedProgressDue(t, store, domain.ItemCounter, domain.CounterRead, "99本", now.Add(-2*time.Hour))

	got := decodeEnvelope[japanese.CounterQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "counter_quiz" || got.Data.ItemKey != "4時" || !got.Data.FromDueQueue || !strings.Contains(got.Data.NextHref, "kind=due") {
		t.Fatalf("due question = %+v (view %q), want 4時, skipping the key the table lacks", got.Data, got.View)
	}

	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	idx := slices.IndexFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemCounter })
	if idx < 0 || home.Cards[idx].Title != "數字量詞" {
		t.Fatalf("home cards %+v, want the counters drill", home.Cards)
	}
}

func TestCounterAnswerAudio(t *testing.T) {
	h := newTestHandler(t)
	attachTestAudioManifest(h, map[string]domain.AudioManifestItem{
		domain.AudioCounterID("6本"): {
			Kind: "counter", Text: "6本", Reading: "ろっぽん",
			File: "counters/6hon.mp3", Rev: "c666",
			TextSHA256: domain.SHA256Hex("6本"),
		},
	})

	tests := []struct {
		name      string
		key       string
		picked    string
		wantAudio string
	}{
		{name: "counter with manifest clip", key: "6本", picked: "ろっぽん", wantAudio: "counters/6hon.mp3?v=c666"},
		{name: "counter without manifest clip", key: "4時", picked: "よじ", wantAudio: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := decodeEnvelope[japanese.CounterAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", url.Values{"kind": {"counter"}, "group": {"all"}, "key": {tc.key}, "picked": {tc.picked}})).Data
			if res.Audio != tc.wantAudio {
				t.Errorf("Audio = %q, want %q", res.Audio, tc.wantAudio)
			}
		})
	}
}
