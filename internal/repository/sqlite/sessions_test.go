package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	if err := s.PutSession(ctx, "live", 42, now.Add(time.Hour)); err != nil {
		t.Fatalf("PutSession live: %v", err)
	}
	if err := s.PutSession(ctx, "stale", -7, now.Add(-time.Second)); err != nil {
		t.Fatalf("PutSession stale: %v", err)
	}

	tests := []struct {
		name   string
		hash   string
		at     time.Time
		wantID int64
		wantOK bool
	}{
		{"live session", "live", now, 42, true},
		{"expired session", "stale", now, 0, false},
		{"unknown session", "missing", now, 0, false},
		{"live session after its expiry", "live", now.Add(time.Hour), 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, ok, err := s.SessionUser(ctx, tt.hash, tt.at)
			if err != nil {
				t.Fatalf("SessionUser: %v", err)
			}
			if id != tt.wantID || ok != tt.wantOK {
				t.Errorf("SessionUser = (%d, %v), want (%d, %v)", id, ok, tt.wantID, tt.wantOK)
			}
		})
	}

	if err := s.PurgeSessions(ctx, now); err != nil {
		t.Fatalf("PurgeSessions: %v", err)
	}
	var rows int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM sessions`).Scan(&rows); err != nil {
		t.Fatalf("count: %v", err)
	}
	if rows != 1 {
		t.Errorf("rows after purge = %d, want only the live session", rows)
	}
}

// A database that predates the sessions table must gain it by migration.
func TestSessionsMigrationOnLegacyDatabase(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/legacy.db"
	seedLegacyDB(t, path, migrationIndex(t, migrationSessions), func(*sql.DB) {})
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.PutSession(ctx, "h", 1, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("PutSession after migration: %v", err)
	}
}
