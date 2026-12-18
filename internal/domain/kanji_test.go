package domain

import (
	"slices"
	"testing"
)

func TestKanjiReadingForms(t *testing.T) {
	cases := []struct {
		raw, display, sound, stem string
	}{
		{"た.べる", "た（べる）", "たべる", "た"},
		{"ニチ", "ニチ", "にち", "にち"},
		{"-か", "か", "か", "か"},
		{"ひと.", "ひと", "ひと", "ひと"},
		{" や- ", "や", "や", "や"},
	}
	for _, c := range cases {
		got := KanjiReadingDisplay(c.raw)
		if got != c.display {
			t.Errorf("KanjiReadingDisplay(%q) = %q, want %q", c.raw, got, c.display)
		}
		if s := KanjiReadingSound(got); s != c.sound {
			t.Errorf("KanjiReadingSound(%q) = %q, want %q", got, s, c.sound)
		}
		if s := KanjiReadingStem(got); s != c.stem {
			t.Errorf("KanjiReadingStem(%q) = %q, want %q", got, s, c.stem)
		}
	}
}

func TestKanjiReadings(t *testing.T) {
	k := Kanji{Char: "食", On: []string{"ショク", "ジキ", "ショク"}, Kun: []string{"た.べる", "く.う", ""}}
	if got, want := k.Readings(), []string{"ショク", "ジキ", "た（べる）", "く（う）"}; !slices.Equal(got, want) {
		t.Errorf("Readings = %v, want %v", got, want)
	}
	if got, want := k.PrimaryReadings(), []string{"ショク", "た（べる）"}; !slices.Equal(got, want) {
		t.Errorf("PrimaryReadings = %v, want %v", got, want)
	}
	if !k.Accepts("く（う）") || k.Accepts("たべる") || k.Accepts("") {
		t.Error("Accepts should match display readings only")
	}
	if (Kanji{Char: "々"}).HasReading() {
		t.Error("a kanji without readings has none")
	}
	if got := (Kanji{Char: "百", On: []string{"ヒャク"}}).PrimaryReadings(); !slices.Equal(got, []string{"ヒャク"}) {
		t.Errorf("on-only PrimaryReadings = %v", got)
	}
}

func TestIsKanjiChar(t *testing.T) {
	for s, want := range map[string]bool{"日": true, "日本": false, "あ": false, "ア": false, "": false, "a": false} {
		if got := IsKanjiChar(s); got != want {
			t.Errorf("IsKanjiChar(%q) = %v, want %v", s, got, want)
		}
	}
}

func TestMergeKanji(t *testing.T) {
	fallback := []Kanji{
		{Char: "日", On: []string{"ニチ"}, Meaning: "日", MeaningEN: "day", Level: LevelN5, Pinyin: "rì"},
		{Char: "月", On: []string{"ゲツ"}, Meaning: "月", Level: LevelN5},
	}
	primary := []Kanji{
		{Char: "日", On: []string{"ニチ", "ジツ"}, MeaningEN: "sun"},
		{Char: "日", On: []string{"ヒ"}},
		{Char: "日本", On: []string{"x"}},
		{Char: "海", On: []string{"カイ"}, Level: LevelN4},
	}
	got := MergeKanji(primary, fallback)
	chars := make([]string, len(got))
	for i, k := range got {
		chars[i] = k.Char
	}
	if want := []string{"日", "海", "月"}; !slices.Equal(chars, want) {
		t.Fatalf("chars = %v, want %v", chars, want)
	}
	if d := got[0]; d.Meaning != "日" || d.MeaningEN != "sun" || d.Level != LevelN5 || len(d.On) != 2 || d.Pinyin != "rì" {
		t.Errorf("merged 日 = %+v, want primary readings and EN with the fallback's zh gloss, level and pinyin", d)
	}
}

func TestCatalogKanjiExamples(t *testing.T) {
	words := []Word{
		{Kanji: "日本語", Kana: "にほんご", Level: LevelN5},
		{Kanji: "毎日", Kana: "まいにち", Level: LevelN5},
		{Kanji: "日曜日", Kana: "にちようび", Level: LevelN5},
		{Kanji: "日記", Kana: "にっき", Level: LevelN4},
		{Kanji: "日", Kana: "ひ", Level: LevelN4},
		{Kana: "ひ", Level: LevelN5},
	}
	cat := NewCatalog(words, nil, nil, nil, nil)
	got := cat.KanjiExamples("日")
	spell := make([]string, len(got))
	for i, w := range got {
		spell[i] = w.Kanji
	}
	if want := []string{"毎日", "日本語", "日曜日"}; !slices.Equal(spell, want) {
		t.Errorf("examples = %v, want %v (N5 first, then shorter)", spell, want)
	}
	if ex := cat.KanjiExamples("火"); len(ex) != 0 {
		t.Errorf("examples for 火 = %v, want none", ex)
	}
	if len(cat.Kanji) != len(StarterKanji) {
		t.Errorf("default kanji = %d, want the starter set", len(cat.Kanji))
	}
	pack := []Kanji{{Char: "海", On: []string{"カイ"}}}
	if with := cat.WithKanji(pack); len(with.Kanji) != 1 || len(cat.Kanji) != len(StarterKanji) || len(with.KanjiExamples("日")) != 3 {
		t.Error("WithKanji should replace the pool on a copy and keep the examples")
	}
}

// The built-in table is hand-written, so check it stays well formed.
func TestStarterKanjiWellFormed(t *testing.T) {
	if len(StarterKanji) < 80 {
		t.Fatalf("StarterKanji has %d entries, want a full N5 starter set", len(StarterKanji))
	}
	seen := map[string]bool{}
	for _, k := range StarterKanji {
		switch {
		case !IsKanjiChar(k.Char):
			t.Errorf("%q is not one kanji", k.Char)
		case seen[k.Char]:
			t.Errorf("%s listed twice", k.Char)
		case !k.HasReading():
			t.Errorf("%s has no reading", k.Char)
		case k.Meaning == "" || k.MeaningEN == "":
			t.Errorf("%s lacks a gloss", k.Char)
		case k.Strokes <= 0:
			t.Errorf("%s has %d strokes", k.Char, k.Strokes)
		case k.Level != LevelN5:
			t.Errorf("%s level %q, want N5", k.Char, k.Level)
		}
		seen[k.Char] = true
		for _, r := range k.On {
			if KanjiReadingSound(r) == r {
				t.Errorf("%s on reading %q should be katakana", k.Char, r)
			}
		}
		for _, r := range k.Kun {
			if KanjiReadingDisplay(r) == "" {
				t.Errorf("%s has an empty kun reading", k.Char)
			}
		}
	}
	for _, kind := range ItemKinds {
		if kind == ItemKanji {
			return
		}
	}
	t.Error("ItemKinds lacks ItemKanji")
}
