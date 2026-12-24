package webapp

import (
	"context"
	"strconv"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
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

// askNewWord asks a question at url, which must teach a word not met before.
func askNewWord(t *testing.T, h *Handler, url string) japanese.VocabQuizView {
	t.Helper()
	got := decodeEnvelope[japanese.VocabQuizView](t, serve(t, h.handleQuiz, url, nil))
	if got.View != "vocab_quiz" || !got.Data.First {
		t.Fatalf("view = %q, first = %v, want a new word", got.View, got.Data.First)
	}
	return got.Data
}

func TestVocabQuizTeachesTheWordsToLearnNextFirst(t *testing.T) {
	kanji := wordWhere(t, domain.LevelN4, domain.Word.HasKanji)
	kana := wordWhere(t, domain.LevelN4, kanaOnly)
	lesson := func(direction domain.WordDirection) func(*testing.T, *Handler) string {
		return func(t *testing.T, h *Handler) string {
			c := importTestCourse(t, h)
			return "/ui/quiz?kind=vocab&direction=" + string(direction) + "&course=" + strconv.FormatInt(c.ID, 10) + "&lesson=1&scope=only"
		}
	}
	round := func(direction domain.WordDirection) func(*testing.T, *Handler) string {
		return func(*testing.T, *Handler) string { return "/ui/quiz?kind=vocab&set=n5&direction=" + string(direction) }
	}
	tests := []struct {
		name string
		url  func(t *testing.T, h *Handler) string
		word domain.Word
		set  domain.WordSet
	}{
		{"a round of another level", round(domain.WordReadingMeaning), kanji, domain.SetN5},
		{"a kanji word by shape", round(domain.WordByShape), kanji, domain.SetN5},
		{"a kana-only word by shape", round(domain.WordByShape), kana, domain.SetN5},
		{"a kanji word in kanji to reading", round(domain.WordKanjiReading), kanji, domain.SetN5},
		{"a kana-only word in kanji to reading", round(domain.WordKanjiReading), kana, domain.SetN5},
		{"a textbook lesson", lesson(domain.WordReadingMeaning), kanji, domain.SetAllWords},
		{"a kana-only word in a textbook lesson", lesson(domain.WordKanjiReading), kana, domain.SetAllWords},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, store := newTestHandlerWithStore(t)
			url := tt.url(t, h)
			if err := h.scheduler.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 100, Timezone: "UTC"}); err != nil {
				t.Fatal(err)
			}
			if err := store.Mark(t.Context(), vocabMarksTestUserID, tt.word.ItemKey(), domain.MarkNext); err != nil {
				t.Fatal(err)
			}

			// Leaving the round before answering must not lose the word, and no
			// draw may put another new word before it.
			var q japanese.VocabQuizView
			for range 20 {
				q = askNewWord(t, h, url)
				if q.Word.ItemKey() != tt.word.ItemKey() {
					t.Fatalf("new word = %q, want the one to learn next, %q", q.Word.ItemKey(), tt.word.ItemKey())
				}
			}
			if q.Set != tt.set {
				t.Errorf("set = %q, want the round to stay on %q", q.Set, tt.set)
			}
		})
	}
}

func kanaOnly(w domain.Word) bool { return !w.HasKanji() }

func wordWhere(t *testing.T, level domain.JLPTLevel, ok func(domain.Word) bool) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level && ok(w) {
			return w
		}
	}
	t.Fatalf("no such %s word in the test catalog", level)
	return domain.Word{}
}
