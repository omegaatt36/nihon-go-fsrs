package domain

import (
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	MarkKnown = study.MarkKnown
	MarkWeak  = study.MarkWeak
	MarkNext  = study.MarkNext
)

func ValidMark(mark string) bool {
	return mark == MarkKnown || mark == MarkWeak || mark == MarkNext
}

func KnownExcludes(kind study.ItemKind) bool {
	return kind == ItemVocab
}

const WeakWeightFactor = 4

func SelectionWeight(base float64, mark string) float64 {
	if mark == MarkWeak {
		return base * WeakWeightFactor
	}
	return base
}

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
