package domain

import (
	"strings"
	"testing"
)

func TestParticleSentenceFormatting(t *testing.T) {
	options := make(map[string]struct{}, len(ParticleOptions))
	for _, p := range ParticleOptions {
		options[p] = struct{}{}
	}
	samples := []ParticleSentence{
		{Key: "水\tみず", Level: LevelN5, Prefix: "冷たい水", Answer: "を", Suffix: "飲む。", Translation: "喝冰水。"},
		{Key: "本\tほん", Level: LevelN5, Prefix: "図書館", Answer: "で", Suffix: "本を読む。", Translation: "在圖書館看書。"},
		{Key: "学生\tがくせい", Level: LevelN5, Prefix: "私", Answer: "は", Suffix: "学生です。", Translation: "我是學生。"},
	}
	for _, s := range samples {
		if _, ok := options[s.Answer]; !ok {
			t.Fatalf("entry %q answer %q is not a target particle", s.Key, s.Answer)
		}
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
