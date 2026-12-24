package webapp

import (
	"fmt"
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// mixedRound, as the direction of a quiz URL, asks a drill to play some of its
// learned items too. It names a round, never a card.
const mixedRound = "mixed"

// listeningShare is how many questions of a mixed round hold one listening
// question on average, so new items keep coming in from their prompt.
const listeningShare = 3

// drillAsk is one direction a question can be asked in, with how to pick its
// item.
type drillAsk[T any] struct {
	direction string
	pick      practice.PickFunc[T]
}

// roundAsks returns the directions to try for the next question, in order. A
// mixed round tries both, so it goes on while either has something to ask.
func roundAsks[T any](direction string, recall, listen drillAsk[T]) []drillAsk[T] {
	if direction != mixedRound {
		return []drillAsk[T]{recall}
	}
	if rand.IntN(listeningShare) == 0 {
		return []drillAsk[T]{listen, recall}
	}
	return []drillAsk[T]{recall, listen}
}

// nextQuestion returns the first question generate builds from what the asks
// pick in pool, and its direction; ok is false when there is none.
func nextQuestion[T, Q any](pool []T, asks []drillAsk[T], generate func(item T, direction string) (Q, bool)) (q Q, direction string, ok bool, err error) {
	for _, ask := range asks {
		i, err := ask.pick(pool)
		if err != nil {
			return q, "", false, fmt.Errorf("pick a %s question: %w", ask.direction, err)
		}
		if i < 0 || i >= len(pool) {
			continue
		}
		if q, ok = generate(pool[i], ask.direction); ok {
			return q, ask.direction, true, nil
		}
	}
	return q, "", false, nil
}

// mixedQuery keeps a mixed round mixed in the links that carry it on.
func mixedQuery(direction string) string {
	if direction != mixedRound {
		return ""
	}
	return "&direction=" + mixedRound
}
