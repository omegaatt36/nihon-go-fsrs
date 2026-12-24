package sqlite

import (
	"context"
	"fmt"
	"slices"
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

// Every table with a user_id either loses a departed guest's rows or is
// explained here, so docs/privacy.md stays true when a table is added.
func TestGuestPurgeCoversEveryTable(t *testing.T) {
	kept := map[string]string{
		"progress":           "purged by age, which decides who has departed",
		"sessions":           "purged when they expire",
		"push_subscriptions": "deleted with their session",
		"access_events":      "the admin's record of accounts",
		"access_tokens":      "guests cannot connect AI assistants",
		"accounts":           "guests are not accounts",
		"card_suggestions":   "written by AI assistants, which guests cannot connect",
		"courses":            "guests cannot import textbooks",
		"identities":         "guests cannot link an outside account",
		"oauth_grants":       "guests cannot connect AI assistants",
		"own_texts":          "guests cannot keep texts",
		"sign_in_codes":      "guests cannot get a sign-in code",
	}
	s := openTestStore(t)
	rows, err := s.db.QueryContext(t.Context(), `SELECT m.name FROM sqlite_master m JOIN pragma_table_info(m.name) c WHERE m.type = 'table' AND c.name = 'user_id' ORDER BY m.name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []string
	for rows.Next() {
		var table string
		if err := rows.Scan(&table); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(tables) < len(guestTables)+len(kept) {
		t.Fatalf("found only %d tables with a user_id: %v", len(tables), tables)
	}
	for _, table := range tables {
		if purged := slices.Contains(guestTables, table); purged == (kept[table] != "") {
			t.Errorf("table %s: purged %v, kept for %q; want exactly one", table, purged, kept[table])
		}
	}
}

func TestGuestPurgeDeletesMilestonesAndReminders(t *testing.T) {
	const departed, practising, signedIn, member = -5, -6, -7, 42
	ctx := t.Context()
	s := openTestStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	users := []int64{departed, practising, signedIn, member}
	for _, id := range users {
		if _, err := s.ReachMilestones(ctx, id, []string{"words:10"}, now); err != nil {
			t.Fatal(err)
		}
		if err := s.UpsertReminderSettings(ctx, id, true, 480, "Asia/Taipei"); err != nil {
			t.Fatal(err)
		}
		if err := s.MarkReminderSent(ctx, id, now); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Upsert(ctx, study.Progress{UserID: departed, ItemKind: domain.ItemKana, ItemKey: "あ", DueAt: now, LastSeen: now.AddDate(0, 0, -8)}); err != nil {
		t.Fatal(err)
	}
	if err := s.Upsert(ctx, study.Progress{UserID: practising, ItemKind: domain.ItemKana, ItemKey: "あ", DueAt: now, LastSeen: now.AddDate(0, 0, -6)}); err != nil {
		t.Fatal(err)
	}
	// A guest who has just arrived has settings before their first answer.
	if err := s.PutSession(ctx, domain.Session{ID: "device", UserID: signedIn, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.AddDate(0, 0, 7)}, "hash"); err != nil {
		t.Fatal(err)
	}

	if err := s.DeleteGuestProgressBefore(ctx, now.AddDate(0, 0, -7)); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"milestones", "reminder_settings", "reminder_dedup"} {
		var left []int64
		for _, id := range users {
			var n int
			if err := s.db.QueryRowContext(ctx, fmt.Sprintf(`SELECT count(*) FROM %s WHERE user_id = ?`, table), id).Scan(&n); err != nil {
				t.Fatal(err)
			}
			if n > 0 {
				left = append(left, id)
			}
		}
		if want := []int64{practising, signedIn, member}; !slices.Equal(left, want) {
			t.Errorf("%s left for %v, want only the departed guest's rows gone: %v", table, left, want)
		}
	}
}
