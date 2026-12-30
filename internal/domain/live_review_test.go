package domain

import (
	"reflect"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/live"
)

func TestCheckLiveAttempt(t *testing.T) {
	eat := Word{Kanji: "食べる", Kana: "たべる"}
	turns := []live.Turn{
		{Role: "model", Text: "「吃」は日本語で？"},
		{Role: "user", Text: "えっと、タベマス。"},
		{Role: "user", Text: "不知道"},
	}
	tests := []struct {
		name string
		in   live.ReviewItem
		want live.Outcome
	}{
		{"inflected answer in katakana counts", live.ReviewItem{Outcome: live.Correct, Direction: string(WordMeaningReading), LearnerSaid: "たべます"}, live.Correct},
		{"quote missing from the learner's turns", live.ReviewItem{Outcome: live.Correct, Direction: string(WordMeaningReading), LearnerSaid: "たべる"}, live.Unclear},
		{"coach's words are not the learner's", live.ReviewItem{Outcome: live.Wrong, Direction: string(WordMeaningReading), LearnerSaid: "日本語"}, live.Unclear},
		{"right answer must contain the word", live.ReviewItem{Outcome: live.Correct, Direction: string(WordMeaningReading), LearnerSaid: "えっと"}, live.Unclear},
		{"meaning answers need no Japanese", live.ReviewItem{Outcome: live.Correct, Direction: string(WordReadingMeaning), LearnerSaid: "えっと"}, live.Correct},
		{"don't know is backed by the quote", live.ReviewItem{Outcome: live.Revealed, Direction: string(WordMeaningReading), LearnerSaid: "不知道"}, live.Revealed},
		{"empty quote", live.ReviewItem{Outcome: live.Wrong, Direction: string(WordMeaningReading)}, live.Unclear},
		{"not asked stays not asked", live.ReviewItem{Outcome: live.NotAsked, LearnerSaid: "anything"}, live.NotAsked},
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
	turns := []live.Turn{
		{Role: "model", Text: "私は学生ます"},
		{Role: "user", Text: "田中さん、は、学生ます。"},
		{Role: "user", Text: "きのう、学校に行きます"},
	}
	right := learner.Correction{Said: "田中さんは学生ます", Target: "田中さんは学生です。", Meaning: "田中先生是學生。"}
	tests := []struct {
		name string
		in   []learner.Correction
		want []learner.Correction
	}{
		{"quoted with different punctuation", []learner.Correction{right}, []learner.Correction{right}},
		{"only the coach said it", []learner.Correction{{Said: "私は学生ます", Target: "私は学生です。", Meaning: "我是學生。"}}, nil},
		{"no change", []learner.Correction{{Said: "田中さんは学生ます", Target: "田中さんは学生ます。", Meaning: "田中先生是學生。"}}, nil},
		{"no meaning", []learner.Correction{{Said: "田中さんは学生ます", Target: "田中さんは学生です。"}}, nil},
		{"same sentence twice", []learner.Correction{right, {Said: "学生ます", Target: "田中さんは学生です", Meaning: "學生。"}}, []learner.Correction{right}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CheckLiveCorrections(tt.in, turns); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("CheckLiveCorrections() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
