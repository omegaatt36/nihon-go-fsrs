package domain

import "testing"

func TestWeakWord(t *testing.T) {
	tests := []struct {
		name string
		mark string
		rows []Progress
		want bool
	}{
		{"unpracticed", "", nil, false},
		{"marked weak", MarkWeak, nil, true},
		{"marked known with one miss", MarkKnown, []Progress{{Wrong: 1}}, false},
		{"one miss", "", []Progress{{Wrong: 1, Correct: 4}}, false},
		{"misses add up across drills", "", []Progress{{Wrong: 1}, {Wrong: 1}}, true},
		{"two misses in one drill", "", []Progress{{Wrong: 2}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := WeakWord(tt.mark, tt.rows); got != tt.want {
				t.Errorf("WeakWord = %v, want %v", got, tt.want)
			}
		})
	}
}
