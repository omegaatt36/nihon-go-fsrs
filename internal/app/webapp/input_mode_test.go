package webapp

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestHistoryInput(t *testing.T) {
	cases := []struct {
		name      string
		formInput InputMode
		want      study.InputMode
	}{
		{"type", InputType, study.InputType},
		{"choice", InputChoice, study.InputChoice},
		{"missing", "", study.InputChoice},
		{"unknown", "voice", study.InputChoice},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := historyInput(tc.formInput); got != tc.want {
				t.Errorf("historyInput(%q) = %d, want %d", tc.formInput, got, tc.want)
			}
		})
	}
}
