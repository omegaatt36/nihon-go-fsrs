// Package learning schedules study items with the FSRS memory model. It knows nothing
// about what is being learned.
package learning

import (
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

type Card struct {
	State          fsrs.State
	Stability      float64
	Difficulty     float64
	RemainingSteps int
	DueAt          time.Time
	Correct        int
	Wrong          int
	LastSeen       time.Time
}

const RetentionBands = 6

var retentionFloor = [RetentionBands]float64{0, 0.5, 0.7, 0.8, 0.9, 0.97}

func RetentionBand(r float64) int {
	for i := RetentionBands - 1; i > 0; i-- {
		if r >= retentionFloor[i] {
			return i
		}
	}
	return 0
}

const TargetRetention = 0.9

// why: shared process-wide scheduler; its parameters must never be mutated after construction
var memory = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.RequestRetention = TargetRetention
	p.EnableFuzz = true
	return fsrs.NewFSRS(p)
}()

const (
	stabilityFloor  = 0.001
	difficultyFloor = 1.0
)

// why: a non-New row below the FSRS floor is corrupt/hand-edited; restart it as new so it can never become permanently unanswerable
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

func (p Card) Reset(now time.Time) Card {
	next := p
	next.State = fsrs.New
	next.Stability = 0
	next.Difficulty = 0
	next.RemainingSteps = 0
	next.DueAt = now
	return next
}
