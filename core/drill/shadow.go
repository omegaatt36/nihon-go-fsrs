package drill

import "github.com/omegaatt36/nihon-go-fsrs/core/study"

const (
	// KindShadow holds sentences the learner repeats aloud and rates themselves.
	KindShadow study.ItemKind = "shadow"
	// ShadowRepeat is the only direction of KindShadow.
	ShadowRepeat = "repeat"
	// ShadowGoal is how many sentences a day asks the learner to repeat.
	ShadowGoal = 3
)

// PickShadow picks the passage that has the most to repeat today, and which of its sentences to
// take: due ones first, then new ones. A passage is the progress keys of its sentences. Those in
// done were repeated today and count toward ShadowGoal. It reports false when nothing is left.
func PickShadow(passages [][]string, due map[string]bool, seen map[string]struct{}, done map[string]bool) (passage int, sentences []int, ok bool) {
	left := ShadowGoal - len(done)
	if left <= 0 {
		return 0, nil, false
	}
	best := -1
	for p, keys := range passages {
		var scheduled, fresh, extra []int
		for i, key := range keys {
			if done[key] {
				continue
			}
			_, introduced := seen[key]
			switch {
			case due[key]:
				scheduled = append(scheduled, i)
			case !introduced:
				fresh = append(fresh, i)
			default:
				extra = append(extra, i)
			}
		}
		score := min(left, len(scheduled))*(ShadowGoal+1) + min(left, len(fresh))
		queue := append(append(scheduled, fresh...), extra...)
		if score <= best || len(queue) == 0 {
			continue
		}
		best = score
		passage, sentences = p, queue[:min(left, len(queue))]
	}
	return passage, sentences, best >= 0
}

// Due adds up the reviews that wait in drills, without shadowing.
func Due(counts map[study.ItemKind]int) int {
	total := 0
	for kind, n := range counts {
		if kind != KindShadow {
			total += n
		}
	}
	return total
}
