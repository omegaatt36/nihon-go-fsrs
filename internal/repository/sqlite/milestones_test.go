package sqlite

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestReachMilestonesKeepsTheFirstTime(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	first := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

	got, err := s.ReachMilestones(ctx, 1, []string{"words:10", "words:25"}, first)
	if err != nil || !slices.Equal(got, []string{"words:10", "words:25"}) {
		t.Fatalf("first ReachMilestones = %v, %v; want both new", got, err)
	}
	got, err = s.ReachMilestones(ctx, 1, []string{"words:10", "words:25", "words:50"}, first.Add(time.Hour))
	if err != nil || !slices.Equal(got, []string{"words:50"}) {
		t.Fatalf("second ReachMilestones = %v, %v; want only words:50 new", got, err)
	}
	all, err := s.Milestones(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 || !all["words:10"].Equal(first) || !all["words:50"].Equal(first.Add(time.Hour)) {
		t.Errorf("Milestones = %v, want words:10 at the first call and words:50 an hour later", all)
	}
	if other, err := s.Milestones(ctx, 2); err != nil || len(other) != 0 {
		t.Errorf("Milestones for another user = %v, %v; want none", other, err)
	}
}

func TestMilestonesOfEarlierProgressAreKeptWithoutATime(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "nihon-go.db")
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	if err := s.Upsert(ctx, study.Progress{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", DueAt: now, LastSeen: now}); err != nil {
		t.Fatal(err)
	}
	// Rerun the milestone migration as an upgrade from the release before it would.
	if _, err := s.db.ExecContext(ctx, migrationMilestones); err != nil {
		t.Fatal(err)
	}

	got, err := s.ReachMilestones(ctx, 1, []string{"words:10"}, now)
	if err != nil || len(got) != 0 {
		t.Fatalf("ReachMilestones after the upgrade = %v, %v; want none announced", got, err)
	}
	if got, err := s.ReachMilestones(ctx, 1, []string{"words:10", "words:25"}, now.Add(time.Hour)); err != nil || !slices.Equal(got, []string{"words:25"}) {
		t.Fatalf("later ReachMilestones = %v, %v; want words:25 new", got, err)
	}
	all, err := s.Milestones(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if at, ok := all["words:10"]; !ok || !at.IsZero() || !all["words:25"].Equal(now.Add(time.Hour)) {
		t.Errorf("Milestones = %v, want words:10 without a time and words:25 dated", all)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}
