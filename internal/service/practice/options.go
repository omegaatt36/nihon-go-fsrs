package practice

import "math/rand/v2"

const (
	OptionCount     = 4
	DistractorCount = OptionCount - 1
)

func ShuffleOptions(options []string) {
	rand.Shuffle(len(options), func(i, j int) { options[i], options[j] = options[j], options[i] })
}
