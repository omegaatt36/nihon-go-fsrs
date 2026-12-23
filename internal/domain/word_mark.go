package domain

import (
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Word marks are per-user labels stored independently of FSRS progress:
// marking known or unmarking never touches memory state, and unmarking
// restores the prior progress untouched.
const (
	// MarkKnown means the learner already knows the item and wants it
	// excluded from new-item selection.
	MarkKnown = "known"
	// MarkWeak means the learner keeps forgetting the item and wants it
	// weighted more heavily during selection.
	MarkWeak = "weak"
	// MarkNext means the learner asked to learn an item they have not met
	// yet, so it is introduced before other new items. It says nothing once
	// the item is met.
	MarkNext = "next"
)

// ValidMark reports whether mark is one of the supported word marks.
func ValidMark(mark string) bool {
	return mark == MarkKnown || mark == MarkWeak || mark == MarkNext
}

// KnownExcludes reports whether a known mark keeps an item out of selection
// for the given kind. Only vocabulary drills are excluded; kana, verb,
// particle, and cloze practice are unaffected.
func KnownExcludes(kind study.ItemKind) bool {
	return kind == ItemVocab
}

// WeakWeightFactor is the multiplier applied to an item's base selection
// weight while it carries a weak mark, so weak items are prioritized over
// unmarked peers among the due items.
const WeakWeightFactor = 4

// SelectionWeight applies the weak-mark priority to a base selection weight.
// Unmarked items keep their base weight unchanged. MarkKnown items are not
// weighted at all; they are removed from selection upstream via KnownExcludes.
func SelectionWeight(base float64, mark string) float64 {
	if mark == MarkWeak {
		return base * WeakWeightFactor
	}
	return base
}

// WeakResets derives the reset progress rows for every vocab direction of
// itemKey, for an explicit forgotten action: each row returns to the New
// state, due immediately. Because marking is not an answer, the
// correct/wrong counts of each row are preserved. Rows for other
// items or kinds are ignored, and the caller's stored rows supply the
// directions — nothing here touches the repository.
//
// Duplicate (ItemKind, ItemKey, Direction) rows in current are the caller's
// problem: each produces its own reset, and the caller's upsert decides the
// winner (last write wins).
func WeakResets(current []study.Progress, userID int64, itemKey string, now time.Time) []study.Progress {
	var resets []study.Progress
	for _, p := range current {
		if p.ItemKind != ItemVocab || p.ItemKey != itemKey || p.UserID != userID {
			continue
		}
		reset := study.Forget(p, now)
		resets = append(resets, reset)
	}
	return resets
}
