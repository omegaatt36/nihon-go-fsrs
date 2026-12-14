package domain

import "testing"

func TestContainsKanji(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"plain kanji", "山", true},
		{"kanji with okurigana", "晴れる", true},
		{"honorific prefix", "お金", true},
		{"mixed kanji and katakana", "消しゴム", true},
		{"katakana loanword", "サラダ", false},
		{"katakana with prolonged mark", "スーツ", false},
		{"hiragana only", "おいしい", false},
		{"empty", "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ContainsKanji(c.in); got != c.want {
				t.Fatalf("ContainsKanji(%q) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func TestSplitAffixes(t *testing.T) {
	cases := []struct {
		name  string
		kanji string
		kana  string
		want  KanaAffixes
	}{
		{"trailing okurigana", "晴れる", "はれる", KanaAffixes{Stem: "晴", Suffix: "れる", Reading: "は"}},
		{"honorific prefix", "お金", "おかね", KanaAffixes{Prefix: "お", Stem: "金", Reading: "かね"}},
		{"both affixes", "お休み", "おやすみ", KanaAffixes{Prefix: "お", Stem: "休", Suffix: "み", Reading: "やす"}},
		{"no affixes", "夏休み", "なつやすみ", KanaAffixes{Stem: "夏休", Suffix: "み", Reading: "なつやす"}},
		{"bare compound", "電車", "でんしゃ", KanaAffixes{Stem: "電車", Reading: "でんしゃ"}},
		{"internal kana", "申し込む", "もうしこむ", KanaAffixes{Stem: "申し込", Suffix: "む", Reading: "もうしこ"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := SplitAffixes(c.kanji, c.kana)
			if !ok {
				t.Fatalf("SplitAffixes(%q, %q) = not ok, want %+v", c.kanji, c.kana, c.want)
			}
			if got != c.want {
				t.Fatalf("SplitAffixes(%q, %q) = %+v, want %+v", c.kanji, c.kana, got, c.want)
			}
		})
	}
}

// Rejections keep broken or misleading entries out of kanji→reading questions.
func TestSplitAffixesRejects(t *testing.T) {
	cases := []struct {
		name  string
		kanji string
		kana  string
	}{
		{"katakana loanword transliterated to hiragana", "サラダ", "さらだ"},
		{"hiragana headword", "おいしい", "おいしい"},
		{"katakana part wrongly transliterated", "消しゴム", "けしごむ"},
		{"source deck pairs two different words", "テープ", "テープレコーダー"},
		{"reading shorter than its own affixes", "お目お", "お"},
		{"reading is nothing but the affixes", "お茶", "お"},
		{"empty reading", "山", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, ok := SplitAffixes(c.kanji, c.kana); ok {
				t.Fatalf("SplitAffixes(%q, %q) = %+v, ok, want not ok", c.kanji, c.kana, got)
			}
		})
	}
}

func TestKanaAffixesStemIsKanjiOnly(t *testing.T) {
	cases := []struct {
		name  string
		kanji string
		kana  string
		want  bool
	}{
		{"single kanji", "晴れる", "はれる", true},
		{"kanji compound", "夏休み", "なつやすみ", true},
		{"internal kana", "申し込む", "もうしこむ", false},
		{"internal kana with prefix", "お問い合わせ", "おといあわせ", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, ok := SplitAffixes(c.kanji, c.kana)
			if !ok {
				t.Fatalf("SplitAffixes(%q, %q) = not ok", c.kanji, c.kana)
			}
			if got := a.StemIsKanjiOnly(); got != c.want {
				t.Fatalf("%+v.StemIsKanjiOnly() = %v, want %v", a, got, c.want)
			}
		})
	}
}

func TestKanaAffixesSharesVisibleAffixes(t *testing.T) {
	haruareru, ok := SplitAffixes("晴れる", "はれる")
	if !ok {
		t.Fatal("SplitAffixes(晴れる, はれる) = not ok")
	}
	cases := []struct {
		other string
		want  bool
	}{
		{"わすれる", true}, // same okurigana, different reading
		{"はなす", false}, // the leak the alignment exists to close
		{"はく", false},
		{"なつやすみ", false},
	}
	for _, c := range cases {
		t.Run(c.other, func(t *testing.T) {
			if got := haruareru.SharesVisibleAffixes(c.other); got != c.want {
				t.Fatalf("SharesVisibleAffixes(%q) = %v, want %v", c.other, got, c.want)
			}
		})
	}

	// A word exposing no affixes constrains nothing, so every reading passes.
	bare, ok := SplitAffixes("電車", "でんしゃ")
	if !ok {
		t.Fatal("SplitAffixes(電車, でんしゃ) = not ok")
	}
	if !bare.SharesVisibleAffixes("はなす") {
		t.Fatal("a prompt with no visible kana should accept any distractor")
	}
}
