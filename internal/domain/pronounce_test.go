package domain

import "testing"

func TestNormalizeKana(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"わたし は がくせい です。", "わたしはがくせいです", true},
		{"コーヒーを", "こおひいお", true},
		{"ラーメン", "らあめん", true},
		{"学生", "", false},
		{"3じ", "じ", false},
	} {
		got, ok := NormalizeKana(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("NormalizeKana(%q) = %q %v, want %q %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestScorePronunciation(t *testing.T) {
	for _, tc := range []struct {
		expected, heard string
		score           int
		marks           string
	}{
		{"わたしはがくせいです", "わたしわがくせーです", 100, ""},
		{"せんせい", "せんせえ", 100, ""},
		{"とうきょう", "とおきょお", 100, ""},
		{"いえ", "ええ", 50, "い>え"},
		{"びょういん", "びよういん", 80, "ょ>よ"},
		{"ありがとう", "ありがと", 80, "う-"},
		{"すし", "すしい", 50, "い+"},
		{"ねこ", "", 0, "ね-こ-"},
	} {
		got := ScorePronunciation(tc.expected, tc.heard)
		marks := ""
		for _, m := range got.Marks {
			switch m.Status {
			case "wrong":
				marks += m.Text + ">" + m.Heard
			case "missing":
				marks += m.Text + "-"
			case "extra":
				marks += m.Text + "+"
			}
		}
		if got.Score != tc.score || marks != tc.marks {
			t.Errorf("Score(%q, %q) = %d %q, want %d %q", tc.expected, tc.heard, got.Score, marks, tc.score, tc.marks)
		}
	}
}
