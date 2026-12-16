package domain

import (
	"reflect"
	"testing"
)

func TestFurigana(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		reading string
		want    []RubySegment
	}{
		{"kanji and kana", "私は学生です。", "わたしはがくせいです。", []RubySegment{{Text: "私", Reading: "わたし"}, {Text: "は"}, {Text: "学生", Reading: "がくせい"}, {Text: "です。"}}},
		{"okurigana", "パンを食べます", "ぱんをたべます", []RubySegment{{Text: "パンを"}, {Text: "食", Reading: "た"}, {Text: "べます"}}},
		{"reading without punctuation", "はい、一つください。", "はい ひとつください", []RubySegment{{Text: "はい、"}, {Text: "一", Reading: "ひと"}, {Text: "つください。"}}},
		{"digits", "3時です", "さんじです", []RubySegment{{Text: "3時", Reading: "さんじ"}, {Text: "です"}}},
		{"kana anchor repeats in the reading", "日本はどこですか", "にほんはどこですか", []RubySegment{{Text: "日本", Reading: "にほん"}, {Text: "はどこですか"}}},
		{"kana only", "こんにちは！", "こんにちは", []RubySegment{{Text: "こんにちは！"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Furigana(tt.text, tt.reading)
			if !ok || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Furigana(%q, %q) = %+v, %v; want %+v", tt.text, tt.reading, got, ok, tt.want)
			}
		})
	}
}

func TestFuriganaMismatch(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		reading string
	}{
		{"kana differs", "私は学生です", "わたしががくせいです"},
		{"reading too short", "学生です", "です"},
		{"reading left over", "です", "ですね"},
		{"reading not kana", "学生", "gakusei"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := Furigana(tt.text, tt.reading); ok {
				t.Errorf("Furigana(%q, %q) = %+v, want no fit", tt.text, tt.reading, got)
			}
		})
	}
}
