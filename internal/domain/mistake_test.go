package domain

import "testing"

func TestReadingSlipOf(t *testing.T) {
	tests := []struct {
		name, expected, picked string
		want                   ReadingSlip
		ok                     bool
	}{
		{"dropped small tsu", "きって", "きて", SlipSmallTsu, true},
		{"added small tsu", "がこう", "がっこう", SlipSmallTsu, true},
		{"dropped long vowel", "おばあさん", "おばさん", SlipLongVowel, true},
		{"dropped おう", "がっこう", "がっこ", SlipLongVowel, true},
		{"えい read as え", "せんせい", "せんせ", SlipLongVowel, true},
		{"katakana long mark", "コーヒー", "こひ", SlipLongVowel, true},
		{"missing voicing", "さんぼん", "さんほん", SlipVoicing, true},
		{"half-voiced", "いっぱい", "いっはい", SlipVoicing, true},
		{"small kana full size", "きょう", "きよう", SlipSmallKana, true},
		{"different word", "みず", "みち", "", false},
		{"same answer", "みず", "ミズ", "", false},
		{"not kana", "水", "みず", "", false},
		{"romaji", "mizu", "midu", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ReadingSlipOf(tt.expected, tt.picked)
			if got != tt.want || ok != tt.ok {
				t.Errorf("ReadingSlipOf(%q, %q) = %q, %t, want %q, %t", tt.expected, tt.picked, got, ok, tt.want, tt.ok)
			}
		})
	}
}
