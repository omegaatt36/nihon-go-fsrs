package practice

import "slices"

// KeepForm returns form when the book has taught it or names no forms, and
// otherwise the form taught most recently.
func KeepForm[F comparable](form F, taught []F) F {
	if len(taught) == 0 || slices.Contains(taught, form) {
		return form
	}
	return taught[len(taught)-1]
}

// ScopedPick narrows the pool a picker chooses from to the items keep
// accepts, so a drill keeps to the textbook while distractors still come from
// the whole pool. A pool with none of them is left whole, so the drill still
// runs before the book has taught any.
func ScopedPick[T any](keep func(T) bool, pick func([]T) (int, error)) func([]T) (int, error) {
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
			return pick(pool)
		}
		j, err := pick(kept)
		if err != nil || j < 0 || j >= len(kept) {
			return -1, err
		}
		return index[j], nil
	}
}
