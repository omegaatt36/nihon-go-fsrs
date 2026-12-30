package learner

import (
	"strings"
	"testing"
)

func TestCorrectionValid(t *testing.T) {
	tests := []struct {
		name string
		c    Correction
		want bool
	}{
		{"fixed particle", Correction{Said: "コーヒーがください。", Target: "コーヒーをください。", Meaning: "請給我咖啡。"}, true},
		{"nothing said", Correction{Target: "コーヒーをください。", Meaning: "請給我咖啡。"}, true},
		{"only punctuation changed", Correction{Said: "はい", Target: "はい。", Meaning: "是。"}, false},
		{"no meaning", Correction{Said: "a", Target: "コーヒーをください。"}, false},
		{"no sentence", Correction{Said: "a", Meaning: "請給我咖啡。"}, false},
		{"too long", Correction{Target: strings.Repeat("あ", CorrectionMaxRunes+1), Meaning: "x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.Valid(); got != tt.want {
				t.Errorf("Valid = %v, want %v", got, tt.want)
			}
		})
	}
}
