package live

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

func TestOutcomeWrites(t *testing.T) {
	tests := []struct {
		outcome      Outcome
		correct, put bool
	}{
		{Correct, true, true},
		{Wrong, false, true},
		{Revealed, false, true},
		{Hinted, false, false},
		{Unclear, false, false},
		{NotAsked, false, false},
		{"made-up", false, false},
	}
	for _, tt := range tests {
		correct, put := tt.outcome.Writes()
		if correct != tt.correct || put != tt.put {
			t.Errorf("%s.Writes() = %v, %v; want %v, %v", tt.outcome, correct, put, tt.correct, tt.put)
		}
	}
}

func TestCheckAttempt(t *testing.T) {
	turns := []Turn{
		{Role: "model", Text: "How do you say 會議?"},
		{Role: "user", Text: "Um, a Meeting."},
		{Role: "user", Text: "I don't know."},
	}
	saysMeeting := func(quote string) bool { return strings.Contains(quote, "meeting") }
	tests := []struct {
		name    string
		in      ReviewItem
		answers func(string) bool
		want    Outcome
	}{
		{"capitals and punctuation do not matter", ReviewItem{Outcome: Correct, LearnerSaid: "a meeting"}, saysMeeting, Correct},
		{"quote missing from the learner's turns", ReviewItem{Outcome: Correct, LearnerSaid: "the meeting"}, saysMeeting, Unclear},
		{"partner's words are not the learner's", ReviewItem{Outcome: Wrong, LearnerSaid: "how do you say"}, saysMeeting, Unclear},
		{"a right answer must hold the word", ReviewItem{Outcome: Correct, LearnerSaid: "um"}, saysMeeting, Unclear},
		{"any quote will do without a check", ReviewItem{Outcome: Correct, LearnerSaid: "um"}, nil, Correct},
		{"a miss needs only the quote", ReviewItem{Outcome: Revealed, LearnerSaid: "I don't know"}, saysMeeting, Revealed},
		{"empty quote", ReviewItem{Outcome: Wrong}, nil, Unclear},
		{"not asked stays not asked", ReviewItem{Outcome: NotAsked, LearnerSaid: "anything"}, nil, NotAsked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckAttempt(tt.in, turns, PlainSpeech, tt.answers); got.Outcome != tt.want {
				t.Errorf("outcome = %s, want %s", got.Outcome, tt.want)
			}
		})
	}
}

func TestCheckCorrections(t *testing.T) {
	turns := []Turn{
		{Role: "model", Text: "They go home"},
		{Role: "user", Text: "She go to work, yesterday."},
	}
	right := learner.Correction{Said: "she go to work", Target: "She went to work.", Meaning: "她去上班了。"}
	tests := []struct {
		name string
		in   []learner.Correction
		want []learner.Correction
	}{
		{"quoted with different punctuation", []learner.Correction{right}, []learner.Correction{right}},
		{"only the partner said it", []learner.Correction{{Said: "They go home", Target: "They went home.", Meaning: "他們回家了。"}}, nil},
		{"no change", []learner.Correction{{Said: "She go to work", Target: "She go to work.", Meaning: "她去上班了。"}}, nil},
		{"no meaning", []learner.Correction{{Said: "She go to work", Target: "She went to work."}}, nil},
		{"same sentence twice", []learner.Correction{right, {Said: "go to work", Target: "She went to work", Meaning: "她上班了。"}}, []learner.Correction{right}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckCorrections(tt.in, turns, PlainSpeech); !slices.Equal(got, tt.want) {
				t.Errorf("CheckCorrections() = %+v, want %+v", got, tt.want)
			}
		})
	}

	many := make([]learner.Correction, 0, MaxCorrections+2)
	for i := range MaxCorrections + 2 {
		many = append(many, learner.Correction{Said: "she go to work", Target: "She went to work " + strconv.Itoa(i), Meaning: "她去上班了。"})
	}
	if got := CheckCorrections(many, turns, PlainSpeech); len(got) != MaxCorrections {
		t.Errorf("kept %d corrections, want at most %d", len(got), MaxCorrections)
	}
}
