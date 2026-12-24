package webapp

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// seedLearnedProgress writes a review-state row that is not due, so the item counts as learned
// without adding to any due count.
func seedLearnedProgress(t *testing.T, store *sqlite.Store, kind study.ItemKind, direction, itemKey string) {
	t.Helper()
	now := time.Now()
	if err := store.Upsert(context.Background(), study.Progress{
		ItemKind:   kind,
		ItemKey:    itemKey,
		Direction:  direction,
		State:      fsrs.Review,
		Stability:  30,
		Difficulty: 5,
		DueAt:      now.Add(24 * time.Hour),
		LastSeen:   now,
	}); err != nil {
		t.Fatalf("seedLearnedProgress: Upsert failed: %v", err)
	}
}

// Written straight to the store: even a wrong answer schedules the next review
// 10 minutes out, so no handler-driven answer produces a due-now row.
func seedDueProgress(t *testing.T, store *sqlite.Store, kind study.ItemKind, direction, itemKey string) {
	t.Helper()
	now := time.Now()
	if err := store.Upsert(context.Background(), study.Progress{
		ItemKind:  kind,
		ItemKey:   itemKey,
		Direction: direction,
		DueAt:     now.Add(-time.Hour),
		LastSeen:  now.Add(-2 * time.Hour),
	}); err != nil {
		t.Fatalf("seedDueProgress: Upsert failed: %v", err)
	}
}

// Picks a kana outside the client-default seion segment, so a broken
// set-filter fails instead of passing by coincidence.
func findKana(t *testing.T, kind domain.KanaKind) domain.Kana {
	t.Helper()
	for _, k := range domain.All {
		if k.Kind == kind {
			return k
		}
	}
	t.Fatalf("no domain.All entry of kind %v", kind)
	return domain.Kana{}
}

// These tests build raw urlencoded bodies by hand, so & and = are structural,
// % and + decode, and net/url rejects a bare ";". Fixtures filter on this
// or a gloss like "delicious; tasty" corrupts the POST instead of failing.
func formSafe(fields ...string) bool {
	for _, f := range fields {
		if strings.ContainsAny(f, "&=%+;") {
			return false
		}
	}
	return true
}

func findWord(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level && formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			return w
		}
	}
	t.Fatalf("no testutil.Words() entry at level %v safe for a raw-encoded form POST", level)
	return domain.Word{}
}

// HasAudio must hold, or FocusWordPicker falls through to a random pick.
func findAudioWord(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level && w.HasAudio() && formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			return w
		}
	}
	t.Fatalf("no audio-bearing testutil.Words() entry at level %v safe for a raw-encoded form POST", level)
	return domain.Word{}
}

func findVerb(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level && domain.IsVerb(w) && formSafe(w.Kanji, w.Kana, w.Romaji, w.Simple) {
			return w
		}
	}
	t.Fatalf("no verb at level %v safe for a raw-encoded form POST", level)
	return domain.Word{}
}

// A due listening row must come back through the mixed queue as the listening
// question shape: empty prompt, audio, and the queue kept after the answer.
func TestDueQuizVocabListeningRendersQuestion(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	word := findAudioWord(t, domain.LevelN5)
	seedDueProgress(t, store, domain.ItemVocab, string(domain.WordListening), word.ItemKey())

	got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due&direction=kanji_to_reading&set=n5", nil))
	q := got.Data
	if got.View != "vocab_quiz" || q.Direction != string(domain.WordListening) || q.Word.ItemKey() != word.ItemKey() {
		t.Fatalf("question = %q %s %q, want the due listening item %q, not the query's kanji_to_reading", got.View, q.Direction, q.Word.ItemKey(), word.ItemKey())
	}
	if !q.PromptAudio || q.Prompt != "" {
		t.Errorf("listening prompt = %q audio %v, want audio and no visible prompt", q.Prompt, q.PromptAudio)
	}

	result := decodeEnvelope[japanese.VocabAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", answerForm(got.View, q, word.Simple))).Data
	if !result.Correct || result.NextHref != webpart.DueNextHref() {
		t.Errorf("result = correct %v next %q, want correct and the queue href", result.Correct, result.NextHref)
	}
	// Post-answer reveal: the exposure the question withheld.
	if result.Word.Kanji != word.Kanji || result.Word.Kana != word.Kana {
		t.Errorf("result word = %q/%q, want %q/%q", result.Word.Kanji, result.Word.Kana, word.Kanji, word.Kana)
	}
}

// End-to-end pin: a stale head row must be skipped, not rendered as a random
// stand-in, and the next resolvable item served exactly.
func TestDueQuizSkipsStaleHeadServesNextResolvable(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	word := findWord(t, domain.LevelN5)

	seedDueProgress(t, store, domain.ItemKana, string(domain.DirectionForward), "ghost\tmissing-from-every-pool")
	seedProgressDue(t, store, domain.ItemVocab, string(domain.WordReadingMeaning), word.ItemKey(), now.Add(-30*time.Minute))

	got := decodeEnvelope[question](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "vocab_quiz" || got.Data.Word.ItemKey() != word.ItemKey() {
		t.Errorf("served %q %q, want the resolvable due item %q", got.View, got.Data.Word.ItemKey(), word.ItemKey())
	}
}

func TestDueQuizReadFailureReturnsServiceUnavailable(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	rec := serveStatus(h.handleQuiz, "/ui/quiz?kind=due", nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503, body = %s", rec.Code, rec.Body.String())
	}
	if got := decodeEnvelopeError(t, rec); got != "failed to load review queue" {
		t.Errorf("error = %q, want a review queue error", got)
	}
}

func TestDueQuizNothingDueRendersUnavailable(t *testing.T) {
	for name, h := range map[string]*Handler{
		"no scheduler configured":    newTestHandler(t),
		"configured but nothing due": newTestHandlerWithDB(t),
	} {
		t.Run(name, func(t *testing.T) {
			if got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil)).View; got != "due_unavailable" {
				t.Errorf("view = %q, want due_unavailable", got)
			}
		})
	}
}
