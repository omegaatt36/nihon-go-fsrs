package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Both gates are structural: only negative userIDs sit in the guest namespace,
// and the staleness cutoff is strictly less-than, so younger rows survive.
func TestDeleteGuestProgressBeforePurgesOnlyNegativeOldRows(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	stale := now.Add(-8 * 24 * time.Hour) // older than the 7-day cutoff
	fresh := now.Add(-6 * 24 * time.Hour) // younger than the 7-day cutoff

	rows := []study.Progress{
		{UserID: -1, ItemKind: domain.ItemKana, ItemKey: "rowA-guest-stale", Direction: "", DueAt: now, Correct: 0, Wrong: 0, LastSeen: stale},
		{UserID: -2, ItemKind: domain.ItemKana, ItemKey: "rowE-guest-stale-gone", Direction: "", DueAt: now, Correct: 0, Wrong: 0, LastSeen: stale},
		{UserID: 0, ItemKind: domain.ItemKana, ItemKey: "rowB-zero-stale", Direction: "", DueAt: now, Correct: 0, Wrong: 0, LastSeen: stale},
		{UserID: 12345, ItemKind: domain.ItemKana, ItemKey: "rowC-telegram-stale", Direction: "", DueAt: now, Correct: 0, Wrong: 0, LastSeen: stale},
		{UserID: -1, ItemKind: domain.ItemKana, ItemKey: "rowD-guest-fresh", Direction: "kana_to_reading", DueAt: now, Correct: 0, Wrong: 0, LastSeen: fresh},
	}
	for _, p := range rows {
		if err := s.Upsert(ctx, p); err != nil {
			t.Fatalf("upsert %+v failed: %v", p, err)
		}
	}
	for _, uid := range []int64{-1, -2, 12345} {
		if err := s.RecordActivityDay(ctx, uid, stale); err != nil {
			t.Fatalf("RecordActivityDay(%d): %v", uid, err)
		}
	}

	cutoff := now.Add(-7 * 24 * time.Hour)
	if err := s.DeleteGuestProgressBefore(ctx, cutoff); err != nil {
		t.Fatalf("DeleteGuestProgressBefore(%v) failed: %v", cutoff, err)
	}

	cases := []struct {
		name      string
		userID    int64
		direction string
		itemKey   string
		wantOK    bool
	}{
		{"A guest-stale deleted", -1, "", "rowA-guest-stale", false},
		{"B zero-stale kept", 0, "", "rowB-zero-stale", true},
		{"C telegram-stale kept", 12345, "", "rowC-telegram-stale", true},
		{"D guest-fresh kept", -1, "kana_to_reading", "rowD-guest-fresh", true},
		{"E expired guest deleted", -2, "", "rowE-guest-stale-gone", false},
	}
	for _, c := range cases {
		_, ok, err := s.Get(ctx, c.userID, domain.ItemKana, c.direction, c.itemKey)
		if err != nil {
			t.Fatalf("%s: Get failed: %v", c.name, err)
		}
		if ok != c.wantOK {
			t.Errorf("%s: Get ok=%v, want %v", c.name, ok, c.wantOK)
		}
	}

	if days, err := s.ActivityDays(ctx, -2); err != nil || len(days) != 0 {
		t.Errorf("expired guest activity days = %v (err %v), want empty", days, err)
	}
	if days, err := s.ActivityDays(ctx, -1); err != nil || len(days) != 1 {
		t.Errorf("active guest activity days = %v (err %v), want 1 kept", days, err)
	}
	if days, err := s.ActivityDays(ctx, 12345); err != nil || len(days) != 1 {
		t.Errorf("telegram user activity days = %v (err %v), want 1 kept", days, err)
	}
}
