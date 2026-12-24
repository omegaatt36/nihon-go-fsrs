package domain

import (
	"strings"
	"testing"
)

func TestBuiltinWordsAreCompleteAndDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, w := range BuiltinWords() {
		if w.Kanji == "" || w.Kana == "" || !w.Level.Valid() || !strings.HasPrefix(w.Simple, "[") || strings.HasPrefix(w.SimpleEN, "[]") {
			t.Errorf("built-in word %+v misses metadata", w)
		}
		if seen[w.ItemKey()] {
			t.Errorf("%s is listed twice", w.Kanji)
		}
		seen[w.ItemKey()] = true
	}
	for _, w := range passageWords {
		for _, s := range StarterWords {
			if w.ItemKey() == s.ItemKey() {
				t.Errorf("%s is already a starter word", w.Kanji)
			}
		}
	}
}

func TestWithBuiltinWordsLeavesOutWhatThePackHas(t *testing.T) {
	pack := []Word{
		{Kanji: "有る", Kana: "ある", Level: LevelN5},
		{Kanji: "かばん", Kana: "かばん", Level: LevelN5},
		{Kanji: "遭う", Kana: "あう", Alts: []string{"会う"}, Level: LevelN5},
		{Kanji: "煎る", Kana: "いる", Level: LevelN2},
		{Kanji: "犬", Kana: "いぬ", Audio: "dog.mp3", Level: LevelN5},
	}
	got := map[string]Word{}
	for _, w := range WithBuiltinWords(pack) {
		got[w.ItemKey()] = w
	}
	for _, key := range []string{"ある\tある", "鞄\tかばん", "会う\tあう"} {
		if _, ok := got[key]; ok {
			t.Errorf("%q was added although the pack has it under another spelling", key)
		}
	}
	// 煎る is harder than いる, so the pack does not have いる.
	for _, key := range []string{"いる\tいる", "日本語\tにほんご", "働く\tはたらく"} {
		if _, ok := got[key]; !ok {
			t.Errorf("%q is missing", key)
		}
	}
	if got["犬\tいぬ"].Audio != "dog.mp3" {
		t.Error("the pack's 犬 lost its audio")
	}
}
