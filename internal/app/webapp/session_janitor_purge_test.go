package webapp

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestBuildGuestPurgeCallbackGating(t *testing.T) {
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	scheduler := practice.NewScheduler(store)

	if cb := buildGuestPurgeCallback(scheduler, true); cb == nil {
		t.Fatalf("buildGuestPurgeCallback(non-nil, true) = nil, want non-nil")
	}
	if cb := buildGuestPurgeCallback(scheduler, false); cb != nil {
		t.Fatalf("buildGuestPurgeCallback(non-nil, false) = non-nil func, want nil")
	}
	if cb := buildGuestPurgeCallback(nil, true); cb != nil {
		t.Fatalf("buildGuestPurgeCallback(nil, true) = non-nil func, want nil")
	}
}

// Rows seed relative to the real clock because the callback computes its cutoff
// from time.Now() at tick time; a fixed past date erases the 7-day boundary.
func TestSessionJanitorPurgesExpiredGuestProgressRows(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	scheduler := practice.NewScheduler(store)

	now := time.Now().UTC()
	rows := []study.Progress{
		{UserID: -1, ItemKind: domain.ItemKana, ItemKey: "old-guest", Direction: "", DueAt: now, LastSeen: now.Add(-8 * 24 * time.Hour)},
		{UserID: -1, ItemKind: domain.ItemKana, ItemKey: "new-guest", Direction: "", DueAt: now, LastSeen: now.Add(-6 * 24 * time.Hour)},
		{UserID: 12345, ItemKind: domain.ItemKana, ItemKey: "positive", Direction: "", DueAt: now, LastSeen: now.Add(-8 * 24 * time.Hour)},
	}
	for _, p := range rows {
		if err := store.Upsert(ctx, p); err != nil {
			t.Fatalf("Upsert %+v failed: %v", p, err)
		}
	}

	cb := buildGuestPurgeCallback(scheduler, true)
	if cb == nil {
		t.Fatalf("buildGuestPurgeCallback(scheduler, true) = nil, want non-nil")
	}

	// Short interval so a tick fires well inside the wait budget.
	sessions := newSessionStoreWithJanitor(newMemorySessionRepo(), time.Hour, 20*time.Millisecond, cb)
	t.Cleanup(sessions.Close)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok, err := store.Get(ctx, -1, domain.ItemKana, "", "old-guest"); err != nil {
			t.Fatalf("Get old-guest failed: %v", err)
		} else if !ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	cases := []struct {
		name    string
		userID  int64
		itemKey string
		wantOK  bool
	}{
		{"old-guest purged (now-8d, negative)", -1, "old-guest", false},
		{"new-guest kept (now-6d, negative)", -1, "new-guest", true},
		{"positive kept (now-8d, positive)", 12345, "positive", true},
	}
	for _, c := range cases {
		_, ok, err := store.Get(ctx, c.userID, domain.ItemKana, "", c.itemKey)
		if err != nil {
			t.Fatalf("%s: Get failed: %v", c.name, err)
		}
		if ok != c.wantOK {
			t.Errorf("%s: Get ok=%v, want %v", c.name, ok, c.wantOK)
		}
	}
}
