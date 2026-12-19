package domain

import "testing"

// ItemKey collapses あ/ア so progress carries across syllabary modes.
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
