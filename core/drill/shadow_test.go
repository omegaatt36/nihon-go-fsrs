package drill

import (
	"slices"
	"testing"
)

func TestPickShadow(t *testing.T) {
	passages := [][]string{{"a", "b", "c", "d"}, {"e", "f", "g"}, {}}
	set := func(keys ...string) map[string]bool {
		out := map[string]bool{}
		for _, k := range keys {
			out[k] = true
		}
		return out
	}
	for _, tt := range []struct {
		name          string
		due, met      []string
		done          []string
		wantPassage   int
		wantSentences []int
		wantNone      bool
	}{
		{name: "new sentences in order", wantSentences: []int{0, 1, 2}},
		{name: "due before new", due: []string{"g"}, met: []string{"g"}, wantPassage: 1, wantSentences: []int{2, 0, 1}},
		{name: "done today counts toward the goal", done: []string{"a", "b"}, wantSentences: []int{2}},
		{name: "a passage with more new ones wins", met: []string{"a", "b", "c", "d"}, wantPassage: 1, wantSentences: []int{0, 1, 2}},
		{name: "met and not due fills up", met: []string{"a", "b", "c", "d", "e", "f", "g"}, wantSentences: []int{0, 1, 2}},
		{name: "goal reached", done: []string{"a", "b", "c"}, wantNone: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			seen := map[string]struct{}{}
			for _, k := range tt.met {
				seen[k] = struct{}{}
			}
			passage, sentences, ok := PickShadow(passages, set(tt.due...), seen, set(tt.done...))
			if ok == tt.wantNone || passage != tt.wantPassage || !slices.Equal(sentences, tt.wantSentences) {
				t.Errorf("PickShadow = %d, %v, %v; want %d, %v", passage, sentences, ok, tt.wantPassage, tt.wantSentences)
			}
		})
	}
	if _, _, ok := PickShadow(nil, nil, nil, nil); ok {
		t.Error("picked a sentence from no passages")
	}
}
