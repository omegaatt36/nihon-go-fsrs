package domain

import (
	"slices"
	"testing"
)

func TestKanjiMandarinHints(t *testing.T) {
	tests := []struct {
		name string
		k    Kanji
		want []MandarinHint
	}{
		{"-ng becomes ウ or イ", Kanji{Char: "生", On: []string{"セイ", "ショウ"}, Pinyin: "shēng"}, []MandarinHint{{MandarinNG, []string{"セイ", "ショウ"}}}},
		{"-n becomes ン", Kanji{Char: "山", On: []string{"サン"}, Pinyin: "shān"}, []MandarinHint{{MandarinN, []string{"サン"}}}},
		{"tone numbers read like tone marks", Kanji{Char: "東", On: []string{"トウ"}, Pinyin: "dong1"}, []MandarinHint{{MandarinNG, []string{"トウ"}}}},
		{"an entering tone needs no pinyin", Kanji{Char: "学", On: []string{"ガク"}}, []MandarinHint{{MandarinEntering, []string{"ガク"}}}},
		{"a one-mora キ is no stop final", Kanji{Char: "気", On: []string{"キ", "ケ"}, Pinyin: "qì"}, nil},
		{"a broken pattern gives no hint", Kanji{Char: "例", On: []string{"レイ"}, Pinyin: "lì"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.k.MandarinHints()
			if !slices.EqualFunc(got, tt.want, func(a, b MandarinHint) bool { return a.Rule == b.Rule && slices.Equal(a.On, b.On) }) {
				t.Errorf("MandarinHints() = %v, want %v", got, tt.want)
			}
		})
	}
}

// Every built-in kanji carries its Mandarin reading, so the hint can show for
// the whole starter set.
func TestStarterKanjiHavePinyin(t *testing.T) {
	for _, k := range StarterKanji {
		if pinyinFinal(k.Pinyin) == "" {
			t.Errorf("%s has no pinyin", k.Char)
		}
	}
	if len(starterPinyin) != len(StarterKanji) {
		t.Errorf("starterPinyin has %d entries for %d kanji", len(starterPinyin), len(StarterKanji))
	}
}
