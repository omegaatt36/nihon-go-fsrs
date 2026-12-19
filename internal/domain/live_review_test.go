package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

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

func TestCheckLiveCorrections(t *testing.T) {
	turns := []LiveTurn{
		{Role: "model", Text: "私は学生ます"},
		{Role: "user", Text: "田中さん、は、学生ます。"},
		{Role: "user", Text: "きのう、学校に行きます"},
	}
	right := LiveCorrection{Said: "田中さんは学生ます", Target: "田中さんは学生です。", Meaning: "田中先生是學生。"}
	tests := []struct {
		name string
		in   []LiveCorrection
		want []LiveCorrection
	}{
		{"quoted with different punctuation", []LiveCorrection{right}, []LiveCorrection{right}},
		{"only the coach said it", []LiveCorrection{{Said: "私は学生ます", Target: "私は学生です。", Meaning: "我是學生。"}}, nil},
		{"no change", []LiveCorrection{{Said: "田中さんは学生ます", Target: "田中さんは学生ます。", Meaning: "田中先生是學生。"}}, nil},
		{"no meaning", []LiveCorrection{{Said: "田中さんは学生ます", Target: "田中さんは学生です。"}}, nil},
		{"same sentence twice", []LiveCorrection{right, {Said: "学生ます", Target: "田中さんは学生です", Meaning: "學生。"}}, []LiveCorrection{right}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckLiveCorrections(tt.in, turns); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("CheckLiveCorrections() = %+v, want %+v", got, tt.want)
			}
		})
	}

	many := make([]LiveCorrection, 0, LiveMaxCorrections+2)
	for i := range LiveMaxCorrections + 2 {
		many = append(many, LiveCorrection{Said: "学校に行きます", Target: strings.Repeat("あ", i+1) + "学校に行きました。", Meaning: "去了學校。"})
	}
	if got := CheckLiveCorrections(many, turns); len(got) != LiveMaxCorrections {
		t.Errorf("kept %d corrections, want at most %d", len(got), LiveMaxCorrections)
	}
}

func TestLiveCorrectionStoredText(t *testing.T) {
	const stored = `{"said":"I walks.","ja":"I walk.","zh":"我走路。","note":""}`
	var line LiveCorrection
	if err := json.Unmarshal([]byte(stored), &line); err != nil {
		t.Fatal(err)
	}
	card := line.Correction().Sentence()
	if card.ItemKey() != "I walk." || card.Meaning != "我走路。" || card.Wrong != "I walks." {
		t.Fatalf("unexpected sentence card: %+v", card)
	}
	raw, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]string
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["ja"] != card.Target || fields["zh"] != card.Meaning {
		t.Fatalf("unexpected stored correction: %s", raw)
	}
}
