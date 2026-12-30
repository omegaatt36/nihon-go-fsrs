package remindertext

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

type dueStub map[int64]map[study.ItemKind]int

func (d dueStub) DueCounts(_ context.Context, userID int64, _ time.Time) (map[study.ItemKind]int, error) {
	return d[userID], nil
}

type senderFake map[int64]string

func (s senderFake) SendReminder(_ context.Context, userID int64, text, _ string) error {
	s[userID] = text
	return nil
}

func TestRunOnceRealStoreSkipsSentAfterRestart(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "nihon-go.db")
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)

	store1, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("open first store: %v", err)
	}
	due := now.Add(-time.Hour)
	for _, p := range []study.Progress{
		{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", DueAt: due, LastSeen: due},
		{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "水\tみず", DueAt: due, LastSeen: due},
		{UserID: 2, ItemKind: domain.ItemKana, ItemKey: "い", DueAt: now.Add(24 * time.Hour), LastSeen: due},
	} {
		if err := store1.Upsert(ctx, p); err != nil {
			t.Fatalf("seed progress %+v: %v", p, err)
		}
	}
	settings := sqlite.ReminderSettingsStore{Store: store1}
	if err := settings.Save(ctx, 1, learner.ReminderSettings{Enabled: true, MinuteOfDay: 0, Timezone: "UTC", Telegram: true}); err != nil {
		t.Fatalf("seed user 1 reminder settings: %v", err)
	}

	dues := dueStub{1: {domain.ItemKana: 1, domain.ItemVocab: 1}}
	first := senderFake{}
	deps1 := reminder.Deps{
		Users:    store1,
		Dues:     dues,
		Dedup:    store1,
		Settings: settings,
		Writer:   Writer{},
		Telegram: first,
		Now:      func() time.Time { return now },
	}
	if _, _, err := deps1.RunOnce(ctx); err != nil {
		t.Fatalf("first cycle: %v", err)
	}
	if len(first) != 1 || first[1] == "" {
		t.Fatalf("first cycle sent = %v, want only user 1 (user 2 is not due)", first)
	}
	if err := store1.Close(); err != nil {
		t.Fatalf("close first store: %v", err)
	}

	store2, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen store after restart: %v", err)
	}
	defer store2.Close()

	second := senderFake{}
	deps2 := reminder.Deps{
		Users:    store2,
		Dues:     dues,
		Dedup:    store2,
		Settings: sqlite.ReminderSettingsStore{Store: store2},
		Writer:   Writer{},
		Telegram: second,
		Now:      func() time.Time { return now },
	}
	if _, _, err := deps2.RunOnce(ctx); err != nil {
		t.Fatalf("post-restart cycle: %v", err)
	}
	if len(second) != 0 {
		t.Fatalf("post-restart cycle sent = %v, want none: dedup must persist across restarts", second)
	}

	marked, err := store2.ReminderSent(ctx, 1, time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("read dedup row for user 1 after restart: %v", err)
	}
	if !marked {
		t.Fatalf("dedup row for user 1 after restart: marked=false, want true")
	}
}
