package practice

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// PickFunc selects, from a question engine's filtered pool, the index of the
// item to ask. Out of range means it found nothing: GeneratePlanned then has
// no question, while Generate falls back to a random one.
type PickFunc[T any] func(pool []T) (int, error)

type keyed interface{ ItemKey() string }

// Focus selects the item whose ItemKey equals key. Retry links, which name one
// missed item, and the review queue use it.
func Focus[T keyed](key string) PickFunc[T] {
	return func(pool []T) (int, error) {
		return slices.IndexFunc(pool, func(item T) bool { return item.ItemKey() == key }), nil
	}
}

// poolPicker asks the scheduler which item of the pool to quiz next.
func poolPicker[T keyed](ctx context.Context, s *Scheduler, userID int64, kind study.ItemKind, direction string, now time.Time) PickFunc[T] {
	return func(pool []T) (int, error) {
		keys := make([]string, len(pool))
		for i, item := range pool {
			keys[i] = item.ItemKey()
		}
		key, err := s.NextKey(ctx, userID, kind, direction, keys, now)
		if err != nil || key == "" {
			return -1, err
		}
		return slices.Index(keys, key), nil
	}
}

// learnedPicker is poolPicker over the items the learner has learned in the
// direction learnedIn, for a listening direction: what the learner cannot read
// yet is not something to catch by ear.
func learnedPicker[T keyed](ctx context.Context, s *Scheduler, userID int64, kind study.ItemKind, learnedIn, direction string, now time.Time) PickFunc[T] {
	return func(pool []T) (int, error) {
		learned, err := s.LearnedKeysIn(ctx, userID, kind, learnedIn)
		if err != nil {
			return -1, fmt.Errorf("load items learned in %s: %w", learnedIn, err)
		}
		keep := func(item T) bool {
			_, ok := learned[item.ItemKey()]
			return ok
		}
		return onlyPick(keep, poolPicker[T](ctx, s, userID, kind, direction, now))(pool)
	}
}

// ScopedPick narrows the pool a picker chooses from to the items keep
// accepts, so a drill keeps to the textbook while distractors still come from
// the whole pool. A pool with none of them is left whole, so the drill still
// runs before the book has taught any.
func ScopedPick[T any](keep func(T) bool, pick PickFunc[T]) PickFunc[T] {
	return func(pool []T) (int, error) {
		if !slices.ContainsFunc(pool, keep) {
			return pick(pool)
		}
		return onlyPick(keep, pick)(pool)
	}
}

// onlyPick is ScopedPick without the fallback: a pool with no item keep
// accepts has nothing to ask.
func onlyPick[T any](keep func(T) bool, pick PickFunc[T]) PickFunc[T] {
	return func(pool []T) (int, error) {
		var index []int
		var kept []T
		for i, item := range pool {
			if keep(item) {
				index = append(index, i)
				kept = append(kept, item)
			}
		}
		if len(kept) == 0 {
			return -1, nil
		}
		j, err := pick(kept)
		if err != nil || j < 0 || j >= len(kept) {
			return -1, err
		}
		return index[j], nil
	}
}
