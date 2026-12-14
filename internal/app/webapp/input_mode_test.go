package webapp

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestHistoryInput(t *testing.T) {
	cases := []struct {
		name      string
		formInput InputMode
		want      domain.InputMode
	}{
		{"type", InputType, domain.InputType},
		{"choice", InputChoice, domain.InputChoice},
		{"missing", "", domain.InputChoice},
		{"unknown", "voice", domain.InputChoice},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := historyInput(tc.formInput); got != tc.want {
				t.Errorf("historyInput(%q) = %d, want %d", tc.formInput, got, tc.want)
			}
		})
	}
}
