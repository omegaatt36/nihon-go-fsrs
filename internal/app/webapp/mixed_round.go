package webapp

import (
	"fmt"
	"math/rand/v2"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

const mixedRound = "mixed"

const listeningShare = 3

type drillAsk[T any] struct {
	direction string
	pick      practice.PickFunc[T]
}

func roundAsks[T any](direction string, recall, listen drillAsk[T]) []drillAsk[T] {
	if direction != mixedRound {
		return []drillAsk[T]{recall}
	}
	if rand.IntN(listeningShare) == 0 {
		return []drillAsk[T]{listen, recall}
	}
	return []drillAsk[T]{recall, listen}
}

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

func mixedQuery(direction string) string {
	if direction != mixedRound {
		return ""
	}
	return "&direction=" + mixedRound
}
