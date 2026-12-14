package domain

import "testing"

func catalogWord(t *testing.T, kanji, kana string) Word {
	t.Helper()
	for _, w := range testFixtureWords() {
		if w.Kanji == kanji && w.Kana == kana {
			return w
		}
	}
	t.Fatalf("%s（%s）is not in the catalog", kanji, kana)
	return Word{}
}

// The deck tag decides the class, so きれい and 嫌い stay な-adjectives despite their final い.
func TestClassifyAdjective(t *testing.T) {
	cases := []struct {
		kanji, kana string
		want        AdjClass
		ok          bool
	}{
		{"高い", "たかい", AdjI, true},
		{"かわいい", "かわいい", AdjI, true},
		{"いい", "いい", AdjI, true},
		{"静か", "しずか", AdjNa, true},
		{"きれい", "きれい", AdjNa, true},
		{"嫌い", "きらい", AdjNa, true},
		{"有名", "ゆうめい", AdjNa, true},
		{"本", "ほん", 0, false},
		{"書く", "かく", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.kana, func(t *testing.T) {
			got, ok := ClassifyAdjective(catalogWord(t, tc.kanji, tc.kana))
			if ok != tc.ok || (ok && got != tc.want) {
				t.Errorf("ClassifyAdjective = %v, %v; want %v, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

// A headword carrying its variant spellings in brackets would print them as the prompt.
func TestClassifyAdjectiveSkipsBracketedHeadwords(t *testing.T) {
	w := Word{Kanji: "うっとうしい【鬱陶しい】", Kana: "うっとうしい", Simple: "[イ形]陰沉"}
	if _, ok := ClassifyAdjective(w); ok {
		t.Error("a bracketed headword joined the adjective pool")
	}
}

func TestConjugateAdjective(t *testing.T) {
	cases := []struct {
		kana  string
		class AdjClass
		want  [6]string // in AdjForms order
	}{
		{"たかい", AdjI, [6]string{"たかくない", "たかかった", "たかくなかった", "たかくて", "たかく", "たかければ"}},
		{"いい", AdjI, [6]string{"よくない", "よかった", "よくなかった", "よくて", "よく", "よければ"}},
		{"かっこいい", AdjI, [6]string{"かっこよくない", "かっこよかった", "かっこよくなかった", "かっこよくて", "かっこよく", "かっこよければ"}},
		{"かわいい", AdjI, [6]string{"かわいくない", "かわいかった", "かわいくなかった", "かわいくて", "かわいく", "かわいければ"}},
		{"しずか", AdjNa, [6]string{"しずかじゃない", "しずかだった", "しずかじゃなかった", "しずかで", "しずかに", "しずかなら"}},
		{"きれい", AdjNa, [6]string{"きれいじゃない", "きれいだった", "きれいじゃなかった", "きれいで", "きれいに", "きれいなら"}},
	}
	for _, tc := range cases {
		for i, form := range AdjForms {
			if got := ConjugateAdjective(tc.kana, tc.class, form); got != tc.want[i] {
				t.Errorf("ConjugateAdjective(%q, %v, %s) = %q, want %q", tc.kana, tc.class, form, got, tc.want[i])
			}
		}
	}
}

func TestAdjFormsAreValidAndLabeled(t *testing.T) {
	seen := map[string]bool{}
	for _, f := range AdjForms {
		if !f.Valid() || f.Label() == "" || f.Default() != f {
			t.Errorf("form %q: valid=%v label=%q default=%q", f, f.Valid(), f.Label(), f.Default())
		}
		if seen[f.Label()] {
			t.Errorf("label %q is shared by two forms", f.Label())
		}
		seen[f.Label()] = true
	}
	if AdjForm("bogus").Default() != AdjNegative {
		t.Error("an unknown form does not fall back to the negative")
	}
}

// Both classes must be present at N5, the default set, or the drill teaches only one pattern.
func TestAdjectivePoolCoversBothClassesAtN5(t *testing.T) {
	counts := map[AdjClass]int{}
	for _, w := range testFixtureWords() {
		if c, ok := ClassifyAdjective(w); ok && w.Level == LevelN5 {
			counts[c]++
		}
	}
	if counts[AdjI] < 3 || counts[AdjNa] < 3 {
		t.Errorf("N5 adjectives = %v, want both classes represented", counts)
	}
}

func TestClassifyAdjectiveEnglishPOSTags(t *testing.T) {
	cases := []struct {
		name  string
		w     Word
		class AdjClass
		ok    bool
	}{
		{"english i-adj", Word{Kanji: "高い", Kana: "たかい", Simple: "[i-adj] high; expensive"}, AdjI, true},
		{"english i-adj requires trailing i", Word{Kanji: "綺麗", Kana: "きれい", Simple: "[i-adj] pretty"}, 0, false},
		{"english na-adj", Word{Kanji: "静か", Kana: "しずか", Simple: "[na-adj] quiet"}, AdjNa, true},
		{"english noun not adjective", Word{Kanji: "本", Kana: "ほん", Simple: "[n] book"}, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ClassifyAdjective(tc.w)
			if ok != tc.ok || (ok && got != tc.class) {
				t.Errorf("ClassifyAdjective(%+v) = (%v, %v), want (%v, %v)", tc.w, got, ok, tc.class, tc.ok)
			}
		})
	}
}
