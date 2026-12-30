package drill

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// PickFunc chooses what to ask from a pool. It returns the item's index, or -1 when
// nothing in the pool should be asked now.
type PickFunc[T any] func(pool []T) (int, error)

// Item has the key its progress is stored under, which must never change.
type Item interface{ ItemKey() string }

// Scheduler chooses the next key to ask. study.Scheduler is one.
type Scheduler interface {
	NextKey(ctx context.Context, userID int64, kind study.ItemKind, direction string, allKeys []string, now time.Time) (string, error)
}

// Progress also knows which items the learner has learned in one direction, for a
// direction that waits until another is learned.
type Progress interface {
	Scheduler
	LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error)
}

// Focus picks the item with one key, such as a card from the review queue.
func Focus[T Item](key string) PickFunc[T] {
	return func(pool []T) (int, error) {
		return slices.IndexFunc(pool, func(item T) bool { return item.ItemKey() == key }), nil
	}
}

// PoolPicker lets the scheduler choose from the pool.
func PoolPicker[T Item](ctx context.Context, s Scheduler, userID int64, kind study.ItemKind, direction string, now time.Time) PickFunc[T] {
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

// LearnedPicker is a PoolPicker over the items already learned in the direction
// learnedIn.
func LearnedPicker[T Item](ctx context.Context, s Progress, userID int64, kind study.ItemKind, learnedIn, direction string, now time.Time) PickFunc[T] {
	return func(pool []T) (int, error) {
		learned, err := s.LearnedKeysIn(ctx, userID, kind, learnedIn)
		if err != nil {
			return -1, fmt.Errorf("load items learned in %s: %w", learnedIn, err)
		}
		keep := func(item T) bool {
			_, ok := learned[item.ItemKey()]
			return ok
		}
		return onlyPick(keep, PoolPicker[T](ctx, s, userID, kind, direction, now))(pool)
	}
}

// ScopedPick keeps to the items that pass keep, or to the whole pool when none does.
func ScopedPick[T any](keep func(T) bool, pick PickFunc[T]) PickFunc[T] {
	return func(pool []T) (int, error) {
		if !slices.ContainsFunc(pool, keep) {
			return pick(pool)
		}
		return onlyPick(keep, pick)(pool)
	}
}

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
