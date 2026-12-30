package learner

import (
	"strings"
	"testing"
)

func TestCardSuggestionValid(t *testing.T) {
	base := CardSuggestion{Source: "Claude", Said: "コーヒーがください。", Target: "コーヒーをください。", Meaning: "請給我咖啡。"}
	tests := []struct {
		name string
		edit func(*CardSuggestion)
		want bool
	}{
		{name: "correction", want: true},
		{name: "plain sentence", edit: func(s *CardSuggestion) { s.Said = "" }, want: true},
		{name: "no meaning", edit: func(s *CardSuggestion) { s.Meaning = "" }},
		{name: "same as said", edit: func(s *CardSuggestion) { s.Said = "コーヒーをください" }},
		{name: "long source", edit: func(s *CardSuggestion) { s.Source = strings.Repeat("a", CorrectionMaxRunes+1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := base
			if tt.edit != nil {
				tt.edit(&s)
			}
			if got := s.Valid(); got != tt.want {
				t.Errorf("Valid() = %v, want %v", got, tt.want)
			}
		})
	}
	if c := base.Correction(); c.Target != base.Target || c.Said != base.Said || c.Meaning != base.Meaning {
		t.Errorf("Correction() = %+v", c)
	}
}
