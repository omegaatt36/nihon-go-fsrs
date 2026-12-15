package domain

import "testing"

func TestLiveOutcomeWrites(t *testing.T) {
	tests := []struct {
		outcome      LiveOutcome
		correct, put bool
	}{
		{LiveCorrect, true, true},
		{LiveWrong, false, true},
		{LiveRevealed, false, true},
		{LiveHinted, false, false},
		{LiveUnclear, false, false},
		{LiveNotAsked, false, false},
		{"made-up", false, false},
	}
	for _, tt := range tests {
		correct, put := tt.outcome.Writes()
		if correct != tt.correct || put != tt.put {
			t.Errorf("%s.Writes() = %v, %v; want %v, %v", tt.outcome, correct, put, tt.correct, tt.put)
		}
	}
}

func TestCheckLiveAttempt(t *testing.T) {
	eat := Word{Kanji: "食べる", Kana: "たべる"}
	turns := []LiveTurn{
		{Role: "model", Text: "「吃」は日本語で？"},
		{Role: "user", Text: "えっと、タベマス。"},
		{Role: "user", Text: "不知道"},
	}
	tests := []struct {
		name string
		in   LiveReviewItem
		want LiveOutcome
	}{
		{"inflected answer in katakana counts", LiveReviewItem{Outcome: LiveCorrect, Direction: WordMeaningReading, LearnerSaid: "たべます"}, LiveCorrect},
		{"quote missing from the learner's turns", LiveReviewItem{Outcome: LiveCorrect, Direction: WordMeaningReading, LearnerSaid: "たべる"}, LiveUnclear},
		{"coach's words are not the learner's", LiveReviewItem{Outcome: LiveWrong, Direction: WordMeaningReading, LearnerSaid: "日本語"}, LiveUnclear},
		{"right answer must contain the word", LiveReviewItem{Outcome: LiveCorrect, Direction: WordMeaningReading, LearnerSaid: "えっと"}, LiveUnclear},
		{"meaning answers need no Japanese", LiveReviewItem{Outcome: LiveCorrect, Direction: WordReadingMeaning, LearnerSaid: "えっと"}, LiveCorrect},
		{"don't know is backed by the quote", LiveReviewItem{Outcome: LiveRevealed, Direction: WordMeaningReading, LearnerSaid: "不知道"}, LiveRevealed},
		{"empty quote", LiveReviewItem{Outcome: LiveWrong, Direction: WordMeaningReading}, LiveUnclear},
		{"not asked stays not asked", LiveReviewItem{Outcome: LiveNotAsked, LearnerSaid: "anything"}, LiveNotAsked},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckLiveAttempt(tt.in, turns, eat); got.Outcome != tt.want {
				t.Errorf("outcome = %s, want %s", got.Outcome, tt.want)
			}
		})
	}
}
