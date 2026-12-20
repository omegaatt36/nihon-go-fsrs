package core_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// flagApp is a study app that is neither Japanese nor this app: it teaches
// which country a flag belongs to. It uses only the public core packages, as
// a second app would once core is its own module, and keeps its cards in a
// map behind the smaller storage contracts.
type flagApp struct {
	cards  map[string]study.Progress
	active map[time.Time]bool
}

var (
	_ study.CardStore   = (*flagApp)(nil)
	_ study.QueueReader = (*flagApp)(nil)
)

const flagKind study.ItemKind = "flag"

func newFlagApp() *flagApp {
	return &flagApp{cards: map[string]study.Progress{}, active: map[time.Time]bool{}}
}

func cardID(userID int64, kind study.ItemKind, direction, key string) string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%s", userID, kind, direction, key)
}

func (a *flagApp) Get(_ context.Context, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	p, ok := a.cards[cardID(userID, kind, direction, itemKey)]
	return p, ok, nil
}

func (a *flagApp) Upsert(_ context.Context, p study.Progress) error {
	a.cards[cardID(p.UserID, p.ItemKind, p.Direction, p.ItemKey)] = p
	return nil
}

func (a *flagApp) RecordActivityDay(_ context.Context, _ int64, day time.Time) error {
	a.active[day] = true
	return nil
}

func (a *flagApp) Due(_ context.Context, userID int64, kind study.ItemKind, direction string, now time.Time, limit int) ([]study.Progress, error) {
	var out []study.Progress
	for _, p := range a.cards {
		if p.UserID == userID && p.ItemKind == kind && p.Direction == direction && !p.DueAt.After(now) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(x, y study.Progress) int { return x.DueAt.Compare(y.DueAt) })
	return out[:min(limit, len(out))], nil
}

func (a *flagApp) SeenKeys(_ context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	seen := map[string]struct{}{}
	for _, p := range a.cards {
		if p.UserID == userID && p.ItemKind == kind && p.Direction == direction {
			seen[p.ItemKey] = struct{}{}
		}
	}
	return seen, nil
}

func (a *flagApp) DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]study.Progress, error) {
	return a.Due(ctx, userID, flagKind, "to_country", now, limit)
}

// answer records one answer the way the app would: read the card, advance
// it with the core's FSRS rules, and store it.
func (a *flagApp) answer(t *testing.T, key string, correct bool, now time.Time) study.Progress {
	t.Helper()
	ctx := t.Context()
	prev, ok, err := a.Get(ctx, 1, flagKind, "to_country", key)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		prev = study.Progress{UserID: 1, ItemKind: flagKind, ItemKey: key, Direction: "to_country"}
	}
	next, err := study.Advance(prev, correct, now)
	if err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if err := a.Upsert(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := a.RecordActivityDay(ctx, 1, now.Truncate(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	return next
}

// A second app can run spaced repetition from the core packages alone: new
// cards, a miss that comes back soon, a right answer that waits longer, and
// a review queue in due order.
func TestASecondAppStudiesWithTheCoreAlone(t *testing.T) {
	app := newFlagApp()
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	missed := app.answer(t, "blue-white-red", false, start)
	known := app.answer(t, "red-white-red", true, start)
	if missed.Wrong != 1 || known.Correct != 1 {
		t.Fatalf("tallies: missed %+v, known %+v", missed, known)
	}
	if !missed.DueAt.Before(known.DueAt) {
		t.Fatalf("a miss is due at %v, after a right answer at %v", missed.DueAt, known.DueAt)
	}

	if due, _ := app.Due(t.Context(), 1, flagKind, "to_country", start, 10); len(due) != 0 {
		t.Fatalf("cards answered just now are due: %+v", due)
	}
	later := known.DueAt
	due, err := app.Due(t.Context(), 1, flagKind, "to_country", later, 10)
	if err != nil || len(due) != 2 || due[0].ItemKey != "blue-white-red" {
		t.Fatalf("queue at %v = %+v (err %v), want both cards, the missed one first", later, due, err)
	}

	again := app.answer(t, "red-white-red", true, later)
	if !again.DueAt.After(later.Add(known.DueAt.Sub(start))) {
		t.Errorf("second right answer is due %v after the review, want a longer gap than the first %v", again.DueAt.Sub(later), known.DueAt.Sub(start))
	}
	if r := again.Retrievability(later); r < 0.89 {
		t.Errorf("recall probability right after a review = %.2f", r)
	}
	if seen, _ := app.SeenKeys(t.Context(), 1, flagKind, "to_country"); len(seen) != 2 || len(app.active) != 1 {
		t.Errorf("seen %v and %d active days, want both flags on one day", seen, len(app.active))
	}
}
