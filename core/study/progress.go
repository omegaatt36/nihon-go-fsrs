// Package study holds what every study app shares about a learner's memory: cards and
// how answers change them, answer history, the daily plan and the store interfaces.
// Each app names its own item kinds and directions.
package study

import (
	"fmt"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/learning"
)

type ItemKind string

const RetentionBands = learning.RetentionBands

var RetentionBandLabels = [RetentionBands]string{"<50%", "50–70%", "70–80%", "80–90%", "90–97%", "97%+"}

func RetentionBand(r float64) int {
	return learning.RetentionBand(r)
}

// InputMode records how an answer was given. It never changes the grade: recognition
// and recall are already separate cards, and grading a picked answer as hard would
// push the card's difficulty up at every review.
type InputMode int

type AnswerAttempt struct {
	ID     string
	Picked string
	// Untaught is set when the item was asked without being shown first. A right first answer
	// then means the learner knew it, so its card skips the learning steps.
	Untaught bool
}

type RecallCount struct {
	Correct int
	Total   int
}

func (c *RecallCount) Add(correct bool) {
	c.Total++
	if correct {
		c.Correct++
	}
}

type RecallReport struct {
	NextDay          RecallCount
	ThreeDays        RecallCount
	UnaidedNextDay   RecallCount
	UnaidedThreeDays RecallCount
	Retention        RecallCount
}

const (
	InputChoice InputMode = iota
	InputType
	InputSpoken
)

// Progress is one learner's memory of one item in one direction. A zero State means
// never answered, or reset by Forget.
type Progress struct {
	UserID         int64
	ItemKind       ItemKind
	ItemKey        string
	Direction      string
	State          fsrs.State
	Stability      float64
	Difficulty     float64
	RemainingSteps int
	DueAt          time.Time
	Correct        int
	Wrong          int
	LastSeen       time.Time
	// RestedUntil is when the card's latest rest ends or ended, and zero without one.
	// Only CardStore.Get and RestStore fill it, and writing a zero value keeps the
	// stored one.
	RestedUntil time.Time
}

type ProgressStats struct {
	Retention    [RetentionBands]int
	TotalCorrect int
	TotalWrong   int
	Last7Days    int
}

type ForecastDay struct {
	Date     string
	DueCount int
}

func (s ProgressStats) Accuracy() float64 {
	total := s.TotalCorrect + s.TotalWrong
	if total == 0 {
		return 0
	}
	return float64(s.TotalCorrect) / float64(total)
}

func (p Progress) card() learning.Card {
	return learning.Card{
		State:          p.State,
		Stability:      p.Stability,
		Difficulty:     p.Difficulty,
		RemainingSteps: p.RemainingSteps,
		DueAt:          p.DueAt,
		Correct:        p.Correct,
		Wrong:          p.Wrong,
		LastSeen:       p.LastSeen,
	}
}

func (p Progress) withCard(card learning.Card) Progress {
	p.State = card.State
	p.Stability = card.Stability
	p.Difficulty = card.Difficulty
	p.RemainingSteps = card.RemainingSteps
	p.DueAt = card.DueAt
	p.Correct = card.Correct
	p.Wrong = card.Wrong
	p.LastSeen = card.LastSeen
	return p
}

func (p Progress) InReview() bool {
	return p.State == fsrs.Review
}

func (p Progress) Retrievability(now time.Time) float64 {
	return p.card().Retrievability(now)
}

func grade(correct bool) fsrs.Rating {
	if correct {
		return fsrs.Good
	}
	return fsrs.Again
}

func Advance(p Progress, correct bool, now time.Time) (Progress, error) {
	return advanceRated(p, grade(correct), now)
}

// AdvanceKnown is Advance for a right answer to an item the learner was never shown.
func AdvanceKnown(p Progress, now time.Time) (Progress, error) {
	return advanceRated(p, fsrs.Easy, now)
}

// AdvanceShadow is Advance for a learner who rates themselves: rating is "again",
// "hard" or "good".
func AdvanceShadow(p Progress, rating string, now time.Time) (Progress, error) {
	switch rating {
	case "again":
		return advanceRated(p, fsrs.Again, now)
	case "hard":
		return advanceRated(p, fsrs.Hard, now)
	case "good":
		return advanceRated(p, fsrs.Good, now)
	default:
		return Progress{}, fmt.Errorf("invalid shadow rating %q", rating)
	}
}

func advanceRated(p Progress, rating fsrs.Rating, now time.Time) (Progress, error) {
	card, err := p.card().Advance(rating, now)
	if err != nil {
		return Progress{}, fmt.Errorf("study: advance %s %q: %w", p.ItemKind, p.ItemKey, err)
	}
	return p.withCard(card), nil
}

// Forget returns p as if it was never answered. A rest ends too, and misses before now
// no longer count toward one.
func Forget(p Progress, now time.Time) Progress {
	p.RestedUntil = now
	return p.withCard(p.card().Reset(now))
}
