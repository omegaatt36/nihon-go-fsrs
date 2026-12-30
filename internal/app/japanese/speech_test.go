package japanese

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestMistakePattern(t *testing.T) {
	tests := []struct {
		name            string
		m               learner.Mistake
		pattern, detail string
		ok              bool
	}{
		{"reading slip", learner.Mistake{Kind: domain.ItemVocab, Expected: "きって", Picked: "きて"}, "small_tsu", "", true},
		{"particle pair in either order", learner.Mistake{Kind: domain.ItemParticle, Expected: "が", Picked: "は"}, "particle", "が・は", true},
		{"verb form", learner.Mistake{Kind: domain.ItemVerb, Direction: "te", Expected: "かいて", Picked: "かって"}, "form", "te", true},
		{"unrelated vocab miss", learner.Mistake{Kind: domain.ItemVocab, Expected: "みず", Picked: "やま"}, "", "", false},
		{"particle left blank", learner.Mistake{Kind: domain.ItemParticle, Expected: "を"}, "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := mistakePattern(tt.m)
			if got.Name != tt.pattern || got.Detail != tt.detail || ok != tt.ok {
				t.Errorf("mistakePattern = %q, %q, %t, want %q, %q, %t", got.Name, got.Detail, ok, tt.pattern, tt.detail, tt.ok)
			}
		})
	}
}

func TestDigestShowsTheReadingOnlyWhenItDiffers(t *testing.T) {
	o := digest([]domain.Word{{Kanji: "水", Kana: "みず", English: "water"}, {Kanji: "ありがとう", Kana: "ありがとう", English: "thank you"}})
	want := []practice.Word{
		{Key: "水\tみず", Text: "水（みず）", Spelling: "水", Meaning: "water"},
		{Key: "ありがとう\tありがとう", Text: "ありがとう", Spelling: "ありがとう", Meaning: "thank you"},
	}
	if !slices.Equal(o.Words, want) {
		t.Errorf("words = %+v, want %+v", o.Words, want)
	}
}
