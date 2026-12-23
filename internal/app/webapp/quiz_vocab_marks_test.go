package webapp

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// DevMode auth pins userID 0 (see requireAuth), so marks are seeded for it.
const vocabMarksTestUserID int64 = 0

// When every vocab word is known-marked, the marks-filtered pool is empty and
// the drill must say so — never a random question resurrecting known words.
func TestVocabQuizAllKnownRendersUnavailable(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	for _, w := range testutil.Words() {
		if err := store.Mark(context.Background(), vocabMarksTestUserID, w.ItemKey(), domain.MarkKnown); err != nil {
			t.Fatalf("Mark(%q): %v", w.ItemKey(), err)
		}
	}
	if got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=all", nil)).View; got != "vocab_unavailable" {
		t.Errorf("view = %q, want vocab_unavailable", got)
	}
}

// Control: with no known marks the same request still serves a question.
func TestVocabQuizWithoutMarksServesQuestion(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	if got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=all", nil)).View; got != "vocab_quiz" {
		t.Errorf("view = %q, want vocab_quiz", got)
	}
}

// askNewWord asks questions at url until one is asked in direction. A round by
// shape draws first which of its two directions to ask.
func askNewWord(t *testing.T, h *Handler, url string, direction domain.WordDirection) vocabQuizView {
	t.Helper()
	for range 50 {
		got := decodeEnvelope[vocabQuizView](t, serve(t, h.handleQuiz, url, nil))
		if got.View != "vocab_quiz" || !got.Data.First {
			t.Fatalf("view = %q, first = %v, want a new word", got.View, got.Data.First)
		}
		if got.Data.Direction == direction {
			return got.Data
		}
	}
	t.Fatalf("no %s question in 50", direction)
	return vocabQuizView{}
}

func TestVocabQuizTeachesTheWordsToLearnNextFirst(t *testing.T) {
	other := firstWord(t, domain.LevelN4)
	tests := []struct {
		name      string
		url       func(t *testing.T, h *Handler) string
		direction domain.WordDirection
		set       domain.WordSet
	}{
		{"a round of another level", func(*testing.T, *Handler) string {
			return "/ui/quiz?kind=vocab&direction=reading_to_meaning&set=n5"
		}, domain.WordReadingMeaning, domain.SetN5},
		{"a round by shape", func(*testing.T, *Handler) string { return "/ui/quiz?kind=vocab&direction=by_shape&set=n5" }, domain.WordKanjiReading, domain.SetN5},
		{"a textbook lesson", func(t *testing.T, h *Handler) string {
			c := importTestCourse(t, h)
			return "/ui/quiz?kind=vocab&direction=reading_to_meaning&course=" + strconv.FormatInt(c.ID, 10) + "&lesson=1&scope=only"
		}, domain.WordReadingMeaning, domain.SetAllWords},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			url := tt.url(t, h)
			if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 100, Timezone: "UTC"}); err != nil {
				t.Fatal(err)
			}
			if err := store.Mark(t.Context(), vocabMarksTestUserID, other.ItemKey(), domain.MarkNext); err != nil {
				t.Fatal(err)
			}

			q := askNewWord(t, h, url, tt.direction)
			if q.Word.ItemKey() != other.ItemKey() {
				t.Fatalf("first word = %q, want the one to learn next, %q", q.Word.ItemKey(), other.ItemKey())
			}
			if q.Set != tt.set {
				t.Errorf("set = %q, want the round to stay on %q", q.Set, tt.set)
			}
			// Leaving the round before answering must not lose the word.
			if again := askNewWord(t, h, url, tt.direction); again.Word.ItemKey() != other.ItemKey() {
				t.Errorf("after leaving the round, first word = %q, want %q", again.Word.ItemKey(), other.ItemKey())
			}

			if err := h.scheduler.RecordAnswer(t.Context(), 0, domain.ItemVocab, string(q.Direction), other.ItemKey(), true, study.InputChoice, time.Now()); err != nil {
				t.Fatal(err)
			}
			if next := h.nextWords(t.Context(), 0); len(next) != 0 {
				t.Errorf("words to learn next after the answer = %v, want none", next)
			}
		})
	}
}

func TestAddNextWordsKeepsTheRoundsOwnPool(t *testing.T) {
	words := testutil.Words()
	next := firstWord(t, domain.LevelN4)
	known := firstWord(t, domain.LevelN5)
	filter := func(pool []domain.Word) []domain.Word {
		return slices.DeleteFunc(pool, func(w domain.Word) bool { return w.ItemKey() == known.ItemKey() })
	}
	got := addNextWords(domain.SetN5, filter, map[string]bool{next.ItemKey(): true})(words)
	for _, w := range got {
		if w.ItemKey() == known.ItemKey() || (w.Level != domain.LevelN5 && w.ItemKey() != next.ItemKey()) {
			t.Errorf("pool holds %s (%s)", w.Kanji, w.Level)
		}
	}
	if !slices.ContainsFunc(got, func(w domain.Word) bool { return w.ItemKey() == next.ItemKey() }) {
		t.Error("pool lacks the word to learn next")
	}
}
