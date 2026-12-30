package learner

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestWeakWord(t *testing.T) {
	tests := []struct {
		name string
		mark string
		rows []study.Progress
		want bool
	}{
		{"unpracticed", "", nil, false},
		{"marked weak", study.MarkWeak, nil, true},
		{"marked known with one miss", study.MarkKnown, []study.Progress{{Wrong: 1}}, false},
		{"one miss", "", []study.Progress{{Wrong: 1, Correct: 4}}, false},
		{"misses add up across drills", "", []study.Progress{{Wrong: 1}, {Wrong: 1}}, true},
		{"two misses in one drill", "", []study.Progress{{Wrong: 2}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WeakWord(tt.mark, tt.rows); got != tt.want {
				t.Errorf("WeakWord = %v, want %v", got, tt.want)
			}
		})
	}
}
