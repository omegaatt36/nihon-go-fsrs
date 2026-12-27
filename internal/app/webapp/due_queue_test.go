package webapp

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func seedProgressDue(t *testing.T, store *sqlite.Store, kind study.ItemKind, direction, itemKey string, dueAt time.Time) {
	t.Helper()
	if err := store.Upsert(context.Background(), study.Progress{
		ItemKind:  kind,
		ItemKey:   itemKey,
		Direction: direction,
		DueAt:     dueAt,
		LastSeen:  dueAt,
	}); err != nil {
		t.Fatalf("seedProgressDue: Upsert failed: %v", err)
	}
}

func answerDueCorrect(t *testing.T, h *Handler, view string, q question) string {
	t.Helper()
	got := decodeEnvelope[struct {
		Correct  bool
		NextHref string
	}](t, serve(t, h.handleAnswer, "/ui/answer", answerForm(view, q, q.Answer)))
	if !got.Data.Correct {
		t.Fatalf("answering %q with %q scored wrong", q.itemKey(view), q.Answer)
	}
	return got.Data.NextHref
}

func TestDueQueueWalksAllThreeKindsInOrder(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()

	kana := findKana(t, domain.KindYoon)
	word := findWord(t, domain.LevelN4)
	verb := findVerb(t, domain.LevelN4)

	seedProgressDue(t, store, domain.ItemKana, string(domain.DirectionReverse), kana.ItemKey(), now.Add(-3*time.Hour))
	seedProgressDue(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), word.ItemKey(), now.Add(-2*time.Hour))
	seedProgressDue(t, store, domain.ItemVerb, string(domain.FormTa), verb.ItemKey(), now.Add(-time.Hour))

	steps := []struct {
		kind      string
		itemKind  study.ItemKind
		direction string
		itemKey   string
	}{
		{"kana", domain.ItemKana, string(domain.DirectionReverse), kana.ItemKey()},
		{"vocab", domain.ItemVocab, string(domain.WordReadingMeaning), word.ItemKey()},
		{"verb", domain.ItemVerb, string(domain.FormTa), verb.ItemKey()},
	}

	for i, step := range steps {
		got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&mode=katakana&direction=forward&set=seion&form=masu", nil))
		q := got.Data
		if kindOfQuestionView[got.View] != step.kind {
			t.Fatalf("step %d: view %q, want a %s question (earliest-due order across drills)", i, got.View, step.kind)
		}
		if !q.FromDueQueue {
			t.Errorf("step %d: question not flagged as from the due queue", i)
		}
		if step.direction != q.Direction && step.direction != string(q.Form) {
			t.Errorf("step %d: direction %q form %q, want the seeded row's %q", i, q.Direction, q.Form, step.direction)
		}
		if step.kind == "kana" && q.Mode != domain.ModeHiragana {
			t.Errorf("step %d: mode %q, want hiragana", i, q.Mode)
		}
		if step.kind != "kana" && q.Word.Level != domain.LevelN4 {
			t.Errorf("step %d: level %q, want the seeded N4 item", i, q.Word.Level)
		}
		if got := q.itemKey(got.View); got != step.itemKey {
			t.Errorf("step %d: served item = %q, want the seeded item %q (not a random pick within the drill)", i, got, step.itemKey)
		}

		if href := answerDueCorrect(t, h, got.View, q); href != webpart.DueNextHref() {
			t.Errorf("step %d: next-question href = %q, want %q (stay in the mixed queue)", i, href, webpart.DueNextHref())
		}

		p, ok, err := store.Get(context.Background(), 0, step.itemKind, step.direction, step.itemKey)
		if err != nil || !ok {
			t.Fatalf("step %d: store.Get(%v, %q, %q) after answering: ok=%v err=%v", i, step.itemKind, step.direction, step.itemKey, ok, err)
		}
		if p.State != fsrs.Learning || p.Correct != 1 {
			t.Errorf("step %d: recorded State = %v Correct = %d, want Learning/1 (one correct answer on a seeded new item)", i, p.State, p.Correct)
		}
		if !p.DueAt.After(now) {
			t.Errorf("step %d: recorded DueAt = %v, want after %v (answering must push it out of the due set)", i, p.DueAt, now)
		}
	}

	if got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)).View; got != "due_unavailable" {
		t.Errorf("view = %q, want due_unavailable once every seeded item has been answered", got)
	}
}

func TestSentenceDrillDueAnswerKeepsQueueHref(t *testing.T) {
	h := newTestHandler(t)
	cloze := testutil.Cloze()[0]
	particle := testutil.Particles()[0]
	for name, form := range map[string]url.Values{
		"cloze":    {"kind": {"cloze"}, "set": {"all"}, "due": {"1"}, "picked": {"間違い"}, "key": {cloze.Key}, "prefix": {cloze.Prefix}},
		"particle": {"kind": {"particle"}, "set": {"all"}, "due": {"1"}, "picked": {"間違い"}, "key": {particle.Key}, "prefix": {particle.Prefix}},
	} {
		t.Run(name, func(t *testing.T) {
			got := decodeEnvelope[struct{ NextHref string }](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
			if got.NextHref != webpart.DueNextHref() {
				t.Errorf("NextHref = %q, want %q", got.NextHref, webpart.DueNextHref())
			}
		})
	}
}
