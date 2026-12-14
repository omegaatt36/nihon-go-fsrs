package sqlite

import (
	"context"
	"testing"
	"time"
)

func TestMarkReminderSentRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	day := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)

	sent, err := s.ReminderSent(ctx, 42, day)
	if err != nil || sent {
		t.Fatalf("before mark: sent=%v err=%v, want false/nil", sent, err)
	}

	if err := s.MarkReminderSent(ctx, 42, day); err != nil {
		t.Fatalf("mark: %v", err)
	}
	if err := s.MarkReminderSent(ctx, 42, day); err != nil {
		t.Fatalf("re-mark same (user, day): %v", err)
	}

	sent, err = s.ReminderSent(ctx, 42, day)
	if err != nil || !sent {
		t.Fatalf("after mark: sent=%v err=%v, want true/nil", sent, err)
	}

	nextDay := day.Add(24 * time.Hour)
	if sent, _ := s.ReminderSent(ctx, 42, nextDay); sent {
		t.Error("next day reported sent before any mark")
	}
	if sent, _ := s.ReminderSent(ctx, 43, day); sent {
		t.Error("other user reported sent before any mark")
	}
}

// The key is the calendar date in day's own location, so an instant that is
// still Aug 26 in UTC is already Aug 27 past midnight JST.
func TestMarkReminderSentKeysByLocalCalendarDate(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	jst := time.FixedZone("JST", 9*3600)
	morningJST := time.Date(2026, 8, 27, 0, 30, 0, 0, jst)

	if err := s.MarkReminderSent(ctx, 1, morningJST); err != nil {
		t.Fatalf("mark: %v", err)
	}

	utcEquivalent := morningJST.UTC()
	if sent, _ := s.ReminderSent(ctx, 1, utcEquivalent); sent {
		t.Fatal("UTC instant of the same moment wrongly matched the JST-date row")
	}

	otherHourSameJSTDay := time.Date(2026, 8, 27, 15, 0, 0, 0, jst)
	if sent, _ := s.ReminderSent(ctx, 1, otherHourSameJSTDay); !sent {
		t.Fatal("same JST date at another hour not found")
	}
}
