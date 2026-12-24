package japanese

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestHeadwordRuby(t *testing.T) {
	word := domain.Word{Kanji: "食べ物", Kana: "たべもの", Simple: "食物"}
	tests := []struct {
		name   string
		answer string
		word   domain.Word
		want   []domain.RubySegment
	}{
		{name: "kanji headword", answer: "食べ物", word: word, want: []domain.RubySegment{{Text: "食", Reading: "た"}, {Text: "べ"}, {Text: "物", Reading: "もの"}}},
		{name: "meaning answer", answer: "食物", word: word},
		{name: "kana answer", answer: "たべもの", word: word},
		{name: "kana-only word", answer: "これ", word: domain.Word{Kanji: "これ", Kana: "これ"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := headwordRuby(tc.answer, tc.word); !slices.Equal(got, tc.want) {
				t.Errorf("headwordRuby(%q) = %+v, want %+v", tc.answer, got, tc.want)
			}
		})
	}
}

// The frontend translates a paradigm's rows by their key.
func TestFormRowsNameTheirForm(t *testing.T) {
	tests := []struct {
		name  string
		rows  []FormRow
		first string
	}{
		{"verb", verbFormRows("食べる", "たべる", domain.VerbIchidan, domain.FormTe), string(domain.FormMasu)},
		{"adjective", adjectiveFormRows("しずか", domain.AdjNa, domain.AdjPast), string(domain.AdjNegative)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.rows) == 0 || tt.rows[0].Key != tt.first {
				t.Errorf("rows = %+v, want the first to be %q", tt.rows, tt.first)
			}
		})
	}
}
