package domain

import "testing"

func TestKanaItemKey(t *testing.T) {
	k := Kana{Hiragana: "あ", Katakana: "ア", Romaji: "a", Kind: KindSeion}
	if got := k.ItemKey(); got != "あ" {
		t.Errorf("Kana.ItemKey() = %q, want %q", got, "あ")
	}
}

func TestWordItemKey(t *testing.T) {
	w := Word{Kanji: "水", Kana: "みず"}
	if got := w.ItemKey(); got != "水\tみず" {
		t.Errorf("Word.ItemKey() = %q, want %q", got, "水\tみず")
	}
}

func TestItemKeyText(t *testing.T) {
	for key, want := range map[string]string{
		"先生\tせんせい": "先生（せんせい）",
		"パン\tパン":   "パン",
		"水\t":      "水",
		"harbor":   "harbor",
	} {
		if got := ItemKeyText(key); got != want {
			t.Errorf("ItemKeyText(%q) = %q, want %q", key, got, want)
		}
	}
}
