package domain

import "testing"

func TestSaysWord(t *testing.T) {
	tests := []struct {
		name string
		line string
		key  string
		want bool
	}{
		{"kanji spelling", "傘を忘れました。", "傘\tかさ", true},
		{"kana reading", "かさがありません。", "傘\tかさ", true},
		{"inflected verb", "コーヒーを飲みました。", "飲む\tのむ", true},
		{"inflected adjective", "ちょっと高かったです。", "高い\tたかい", true},
		{"inflected kana verb", "たべました。", "食べる\tたべる", true},
		{"kana-only word", "ちょっとまってください。", "ちょっと\tちょっと", true},
		{"absent", "水をください。", "傘\tかさ", false},
		{"a lone kana stem does not match", "いいえ。", "いる\tいる", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SaysWord(tt.line, tt.key); got != tt.want {
				t.Errorf("SaysWord(%q, %q) = %t, want %t", tt.line, tt.key, got, tt.want)
			}
		})
	}
}
