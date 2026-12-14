package webapp

import (
	"context"
	"testing"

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
