package drill

import (
	"iter"
	"math/rand/v2"
)

const (
	// OptionCount is how many answers a question offers.
	OptionCount = 4
	// DistractorCount is how many of them are wrong.
	DistractorCount = OptionCount - 1
)

// ShuffleOptions puts options in random order, in place.
func ShuffleOptions(options []string) {
	rand.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
}

func atLeast[T any](n int, items iter.Seq[T]) bool {
	for range items {
		if n--; n <= 0 {
			return true
		}
	}
	return n <= 0
}
