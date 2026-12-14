package telegrambot

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

// TestSQLiteSettingsStoreRoundtrip drives the adapter through the real SQLite
// store: an absent row reads as the disabled defaults, and a saved row
// roundtrips intact through a fresh store handle (restart semantics).
func TestSQLiteSettingsStoreRoundtrip(t *testing.T) {
	local := time.Local
	saoPaulo, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		t.Fatal(err)
	}
	time.Local = saoPaulo
	t.Cleanup(func() { time.Local = local })
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "nihon-go.db")

	store, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	adapter := SQLiteSettingsStore{Store: store}

	got, err := adapter.Get(ctx, 42)
	if err != nil {
		t.Fatalf("get settings for absent user: %v", err)
	}
	defaults := domain.DefaultReminderSettings()
	if defaults.Timezone != "America/Sao_Paulo" {
		t.Fatalf("default timezone = %q, want the process zone", defaults.Timezone)
	}
	if got != defaults {
		t.Fatalf("absent user settings = %+v, want defaults %+v", got, defaults)
	}

	want := domain.ReminderSettings{Enabled: true, MinuteOfDay: 1350, Timezone: "America/St_Johns"}
	if err := adapter.Save(ctx, 42, want); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}

	store2, err := sqlite.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	defer store2.Close()

	got, err = SQLiteSettingsStore{Store: store2}.Get(ctx, 42)
	if err != nil {
		t.Fatalf("get settings after restart: %v", err)
	}
	if got != want {
		t.Fatalf("settings after restart = %+v, want %+v", got, want)
	}
}
