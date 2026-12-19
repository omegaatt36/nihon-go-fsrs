package learning_test

import (
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/internal/learning"
)

func TestCardLifecycle(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	var card learning.Card
	for _, step := range []struct {
		rating         fsrs.Rating
		state          fsrs.State
		correct, wrong int
	}{
		{fsrs.Good, fsrs.Learning, 1, 0},
		{fsrs.Good, fsrs.Review, 2, 0},
		{fsrs.Again, fsrs.Relearning, 2, 1},
		{fsrs.Hard, fsrs.Relearning, 3, 1},
	} {
		next, err := card.Advance(step.rating, now)
		if err != nil {
			t.Fatal(err)
		}
		if next.State != step.state || next.Correct != step.correct || next.Wrong != step.wrong ||
			!next.LastSeen.Equal(now) || !next.DueAt.After(now) {
			t.Fatalf("after %v at %v, got %+v, want %+v", step.rating, now, next, step)
		}
		card, now = next, next.DueAt
	}
	reset := card.Reset(now)
	want := learning.Card{DueAt: now, Correct: 3, Wrong: 1, LastSeen: card.LastSeen}
	if reset != want || reset.Retrievability(now) != 0 {
		t.Fatalf("reset = %+v, want %+v with no recall", reset, want)
	}
}

func TestRecallDecay(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	card := learning.Card{State: fsrs.Review, Stability: 10, Difficulty: 5, LastSeen: now}
	if got := card.Retrievability(now.AddDate(0, 0, 10)); got < 0.899 || got > 0.901 {
		t.Errorf("recall at stability = %v, want 0.9", got)
	}
	for index, floor := range []float64{0, 0.5, 0.7, 0.8, 0.9, 0.97} {
		if got := learning.RetentionBand(floor); got != index {
			t.Errorf("RetentionBand(%v) = %d, want %d", floor, got, index)
		}
	}
}
