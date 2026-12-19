package telegrambot

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// TestRunOnceRealStoreSkipsSentAfterRestart drives runOnce end to end against
// the real SQLite store and practice scheduler (only the Telegram send is
// stubbed), then reopens the same database file as a second "process" and
// verifies the restart semantics: an already-sent user is not messaged again.
func TestRunOnceRealStoreSkipsSentAfterRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nihon-go.db")
	// UTC on purpose: user 1's settings use offset 0, so the dedup day in the
	// assertion below is 2026-08-27 regardless of the host's time zone.
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)

	store1, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("open first store: %v", err)
	}
	due := now.Add(-time.Hour)
	for _, p := range []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", DueAt: due, LastSeen: due},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", DueAt: due, LastSeen: due},
		// User 2 has progress but nothing due today, so runOnce must stay silent.
		{UserID: 2, ItemKind: domain.ItemKana, ItemKey: "い", DueAt: now.Add(24 * time.Hour), LastSeen: due},
	} {
		if err := store1.Upsert(ctx, p); err != nil {
			t.Fatalf("seed progress %+v: %v", p, err)
		}
	}
	// User 1 opts in at 00:00 UTC; user 2 stays on the disabled default.
	settings := SQLiteSettingsStore{Store: store1}
	if err := settings.Save(ctx, 1, domain.ReminderSettings{Enabled: true, MinuteOfDay: 0, Timezone: "UTC"}); err != nil {
		t.Fatalf("seed user 1 reminder settings: %v", err)
	}

	first := &senderStub{}
	deps1 := ReminderDeps{
		Users:    store1,
		Dues:     practice.NewScheduler(store1),
		Dedup:    SQLiteDedup{Store: store1},
		Settings: settings,
		Sender:   first,
		Now:      fixedClock(now),
	}
	if err := runOnce(ctx, deps1, now); err != nil {
		t.Fatalf("first-cycle runOnce: %v", err)
	}
	if len(first.sent) != 1 || first.sent[1] == "" {
		t.Fatalf("first cycle sent = %v, want only user 1 (user 2 is not due)", first.sent)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}

	store2, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen store after restart: %v", err)
	}
	defer store2.Close()

	second := &senderStub{}
	deps2 := ReminderDeps{
		Users:    store2,
		Dues:     practice.NewScheduler(store2),
		Dedup:    SQLiteDedup{Store: store2},
		Settings: SQLiteSettingsStore{Store: store2},
		Sender:   second,
		Now:      fixedClock(now),
	}
	if err := runOnce(ctx, deps2, now); err != nil {
		t.Fatalf("post-restart runOnce: %v", err)
	}
	if len(second.sent) != 0 {
		t.Fatalf("post-restart cycle sent = %v, want none: dedup must persist across restarts", second.sent)
	}

	marked, err := store2.ReminderSent(ctx, 1, time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("read dedup row for user 1 after restart: %v", err)
	}
	if !marked {
		t.Fatalf("dedup row for user 1 after restart: marked=false, want true")
	}
}
