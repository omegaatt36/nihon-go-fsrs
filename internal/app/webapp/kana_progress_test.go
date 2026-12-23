package webapp

import (
	"encoding/json"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestDueTechnicalSkipLeavesProgressAndServesNextCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	seedDueProgress(t, store, domain.ItemKana, "listening", "あ")
	seedProgressDue(t, store, domain.ItemKana, "forward", "い", time.Now().Add(-30*time.Minute))
	value, err := json.Marshal([]string{"kana", "listening", "あ"})
	if err != nil {
		t.Fatal(err)
	}
	q := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&skip="+url.QueryEscape(string(value)), nil))
	if q.Data.Hiragana != "い" || q.Data.Direction != "forward" {
		t.Fatalf("skip repeated blocked card: %+v", q.Data)
	}
	p, _, err := store.Get(t.Context(), 0, domain.ItemKana, "listening", "あ")
	if err != nil || p.Correct != 0 || p.Wrong != 0 || !p.DueAt.Before(time.Now()) {
		t.Fatalf("technical skip changed progress: %+v, %v", p, err)
	}
}

func TestDueQuizSkipsRemovedVerbsBeyondInitialWindow(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	seedDueProgress(t, store, domain.ItemVerb, "masu", "旅行\tりょこう")
	for i := range 15 {
		seedDueProgress(t, store, domain.ItemVerb, "masu", "removed-verb-"+strconv.Itoa(i))
	}
	seedProgressDue(t, store, domain.ItemKana, "forward", "あ", time.Now().Add(-30*time.Minute))
	q := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if q.View != "quiz" || q.Data.Hiragana != "あ" {
		t.Fatalf("stale verbs shadow valid due card: %s %+v", q.View, q.Data)
	}
}

func TestKanaScriptsKeepIndependentProgressAndDueQuestions(t *testing.T) {
	for _, direction := range []domain.Direction{domain.DirectionForward, domain.DirectionReverse, domain.DirectionListening, domain.DirectionWriting} {
		t.Run(string(direction), func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			form := url.Values{"kind": {"kana"}, "key": {"あ"}, "mode": {"katakana"}, "direction": {string(direction)}, "picked": {"ア"}}
			if direction == domain.DirectionReverse {
				form.Set("picked", "a")
			}
			serve(t, h.handleAnswer, "/ui/answer", form)
			rows, err := store.ItemProgress(t.Context(), 0, domain.ItemKana, "あ")
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows = %+v, %v", rows, err)
			}
			want := "katakana:" + string(direction)
			if rows[0].Direction != want {
				t.Fatalf("stored direction = %s, want %s", rows[0].Direction, want)
			}
			p := rows[0]
			p.DueAt = time.Now().Add(-time.Minute)
			if err := store.Upsert(t.Context(), p); err != nil {
				t.Fatal(err)
			}
			q := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
			if q.Data.Mode != domain.ModeKatakana || q.Data.Direction != string(direction) {
				t.Fatalf("due question = %+v", q.Data)
			}
			serve(t, h.handleAnswer, "/ui/answer", answerForm(q.View, q.Data, q.Data.Answer))
			form.Set("mode", "hiragana")
			form.Set("picked", "あ")
			if direction == domain.DirectionReverse {
				form.Set("picked", "a")
			}
			serve(t, h.handleAnswer, "/ui/answer", form)
			rows, err = store.ItemProgress(t.Context(), 0, domain.ItemKana, "あ")
			if err != nil || len(rows) != 2 {
				t.Fatalf("scripts merged: %+v, %v", rows, err)
			}
			href := h.reviewRetryHref(domain.ItemKana, "あ", want, false)
			u, err := url.Parse(href)
			if err != nil || u.Query().Get("mode") != "katakana" || u.Query().Get("direction") != string(direction) {
				t.Fatalf("retry href = %s, %v", href, err)
			}
		})
	}
}
