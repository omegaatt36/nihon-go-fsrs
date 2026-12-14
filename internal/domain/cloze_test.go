package domain

import (
	"strings"
	"testing"
)

func TestClozeSentenceFormatting(t *testing.T) {
	samples := []ClozeSentence{
		{Key: "本\tほん", Level: LevelN5, Prefix: "図書館で", Answer: "本", Suffix: "を読む。", KanjiBlank: true, Translation: "在圖書館看書。"},
		{Key: "学生\tがくせい", Level: LevelN5, Prefix: "私は", Answer: "学生", Suffix: "です。", KanjiBlank: true, Translation: "我是學生。"},
		{Key: "かばん\tかばん", Level: LevelN5, Prefix: "新しい", Answer: "かばん", Suffix: "を買う。", KanjiBlank: false, Translation: "買新包包。"},
	}
	for _, s := range samples {
		if s.ItemKey() != s.Key {
			t.Fatalf("ItemKey() = %q, want %q", s.ItemKey(), s.Key)
		}
		if s.Prompt() != s.Prefix+"◯"+s.Suffix {
			t.Fatalf("Prompt() = %q", s.Prompt())
		}
		if !strings.Contains(s.Full(), s.Answer) || s.Prompt() == s.Full() {
			t.Fatalf("entry %q did not round-trip cleanly: %q vs %q", s.Key, s.Prompt(), s.Full())
		}
	}
}
