package domain

import "testing"

func TestKanaToRomaji(t *testing.T) {
	cases := []struct {
		name, kana, want string
	}{
		{name: "basic hiragana", kana: "あいうえお", want: "aiueo"},
		{name: "basic katakana", kana: "カタカナ", want: "katakana"},
		{name: "yoon compound", kana: "きょう", want: "kyou"},
		{name: "sokuon hiragana", kana: "がっこう", want: "gakkou"},
		{name: "sokuon katakana", kana: "コップ", want: "koppu"},
		{name: "long vowel mark", kana: "コーヒー", want: "koohii"},
		{name: "foreign compound in Gaikoku", kana: "ティヴァ", want: "tiva"},
		{name: "standalone vu and small kana fallback", kana: "ヴ・ぁ", want: "vu・a"},
		{name: "leading prolonged sound mark", kana: "ーあ", want: "a"},
		{name: "passthrough punctuation", kana: "a-1。", want: "a-1。"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := KanaToRomaji(tc.kana); got != tc.want {
				t.Errorf("KanaToRomaji(%q) = %q, want %q", tc.kana, got, tc.want)
			}
		})
	}
}
