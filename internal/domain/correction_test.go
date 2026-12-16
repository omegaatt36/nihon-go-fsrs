package domain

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
		{"fixed particle", Correction{Said: "コーヒーがください。", JA: "コーヒーをください。", ZH: "請給我咖啡。"}, true},
		{"nothing said", Correction{JA: "コーヒーをください。", ZH: "請給我咖啡。"}, true},
		{"only punctuation changed", Correction{Said: "はい", JA: "はい。", ZH: "是。"}, false},
		{"no meaning", Correction{Said: "a", JA: "コーヒーをください。"}, false},
		{"no sentence", Correction{Said: "a", ZH: "請給我咖啡。"}, false},
		{"too long", Correction{JA: strings.Repeat("あ", CorrectionMaxRunes+1), ZH: "x"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.Valid(); got != tt.want {
				t.Errorf("Valid = %v, want %v", got, tt.want)
			}
		})
	}
}
