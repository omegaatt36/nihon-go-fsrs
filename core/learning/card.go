// Package learning schedules study items with the FSRS memory model: card
// state transitions, recall probability and retention bands. It knows nothing
// about what is being learned.
package learning

import (
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

type Card struct {
	State fsrs.State
	// Stability is the number of days over which recall probability decays to 90%.
	Stability  float64
	Difficulty float64
	// RemainingSteps counts the learning or relearning steps still ahead of the item.
	RemainingSteps int
	DueAt          time.Time
	Correct        int
	Wrong          int
	LastSeen       time.Time
}

// RetentionBands is the number of buckets RetentionBand sorts a recall probability into.
const RetentionBands = 6

// retentionFloor[i] is the lowest retrievability that lands in band i.
var retentionFloor = [RetentionBands]float64{0, 0.5, 0.7, 0.8, 0.9, 0.97}

// RetentionBand returns the band index in [0, RetentionBands) for a retrievability in [0,1].
func RetentionBand(r float64) int {
	for i := RetentionBands - 1; i > 0; i-- {
		if r >= retentionFloor[i] {
			return i
		}
	}
	return 0
}

// TargetRetention is the share of scheduled reviews the scheduler plans to be
// answered correctly: it spaces each card so its recall probability falls to
// this value on the due date.
const TargetRetention = 0.9

// memory is the shared FSRS scheduler with the library's default weights, the
// TargetRetention and short-term steps (a miss comes back in minutes). Fuzz
// spreads items learned together across neighboring days instead of stacking
// them on one. Parameters are never mutated after construction.
var memory = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.RequestRetention = TargetRetention
	p.EnableFuzz = true
	return fsrs.NewFSRS(p)
}()

// stabilityFloor and difficultyFloor are the lowest memory values go-fsrs accepts on a non-New card.
const (
	stabilityFloor  = 0.001
	difficultyFloor = 1.0
)

// card projects p onto the library's card. A non-New row whose memory state is below the
// library's floor (a corrupt or hand-edited row) restarts as a new card, so one bad row can never
// make an item permanently unanswerable.
func (p Card) card(now time.Time) fsrs.Card {
	if p.State != fsrs.New && (p.Stability < stabilityFloor || p.Difficulty < difficultyFloor) {
		return fsrs.NewCard(now)
	}
	lastReview := p.LastSeen
	if lastReview.After(now) {
		lastReview = now
	}
	return fsrs.Card{
		Due:            p.DueAt,
		Stability:      p.Stability,
		Difficulty:     p.Difficulty,
		State:          p.State,
		RemainingSteps: p.RemainingSteps,
		LastReview:     lastReview,
		Reps:           uint64(p.Correct + p.Wrong),
		Lapses:         uint64(p.Wrong),
	}
}

// Retrievability is the probability in [0,1] that the learner recalls the item at now.
// An item that was never answered, or was reset to New, has none.
func (p Card) Retrievability(now time.Time) float64 {
	r, err := memory.Retrievability(p.card(now), now)
	if err != nil {
		return 0
	}
	return r
}

func (p Card) Advance(rating fsrs.Rating, now time.Time) (Card, error) {
	info, err := memory.Next(p.card(now), now, rating)
	if err != nil {
		return Card{}, err
	}
	next := p
	next.State = info.Card.State
	next.Stability = info.Card.Stability
	next.Difficulty = info.Card.Difficulty
	next.RemainingSteps = info.Card.RemainingSteps
	next.DueAt = info.Card.Due
	next.LastSeen = now
	if rating != fsrs.Again {
		next.Correct++
	} else {
		next.Wrong++
	}
	return next, nil
}

// Reset makes a card due immediately and preserves its answer history.
func (p Card) Reset(now time.Time) Card {
	next := p
	next.State = fsrs.New
	next.Stability = 0
	next.Difficulty = 0
	next.RemainingSteps = 0
	next.DueAt = now
	return next
}
