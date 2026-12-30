package drill

import "github.com/omegaatt36/nihon-go-fsrs/core/study"

const (
	// KindShadow holds sentences the learner repeats aloud and rates themselves.
	KindShadow study.ItemKind = "shadow"
	// ShadowRepeat is the only direction of KindShadow.
	ShadowRepeat = "repeat"
)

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
