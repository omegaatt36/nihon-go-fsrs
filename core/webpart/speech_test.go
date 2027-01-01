package webpart

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

func TestSpeechWithDefaultsComparesPlainText(t *testing.T) {
	s := Speech{}.WithDefaults()
	turns := []live.Turn{{Role: "model", Text: "What floats?"}, {Role: "user", Text: "A ship!"}}
	if got := s.CheckAttempt(live.ReviewItem{Outcome: live.Correct, LearnerSaid: "a ship"}, turns); got.Outcome != live.Correct {
		t.Errorf("outcome = %q, want the quote found", got.Outcome)
	}
	if got := s.CheckAttempt(live.ReviewItem{Outcome: live.Correct, LearnerSaid: "a dock"}, turns); got.Outcome != live.Unclear {
		t.Errorf("outcome = %q, want unclear for words nobody said", got.Outcome)
	}
	word := live.ReviewItem{Item: live.Item{Text: "dock"}, Outcome: live.Correct, Direction: s.ToWord, LearnerSaid: "a ship"}
	if got := s.CheckAttempt(word, turns); got.Outcome != live.Unclear {
		t.Errorf("outcome = %q, want unclear for a right answer without the word", got.Outcome)
	}
	word.Direction = s.ToMeaning
	if got := s.CheckAttempt(word, turns); got.Outcome != live.Correct {
		t.Errorf("outcome = %q, want a meaning accepted in any words", got.Outcome)
	}
	if got := s.CheckCorrections([]learner.Correction{{Said: "A ship", Target: "It is a ship.", Meaning: "是一艘船。"}}, turns); len(got) != 1 {
		t.Errorf("corrections = %+v, want the one the learner said", got)
	}
	if s.Label("ship") != "ship" || !s.Says("Ship it!", "ship") || s.Says("A dock!", "ship") || s.Ruby("ship", "ʃɪp") != nil {
		t.Error("a language that brings nothing still changed a word")
	}
}
