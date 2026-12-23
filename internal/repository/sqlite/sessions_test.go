package sqlite

import (
	"context"
	"database/sql"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func putTestSession(t *testing.T, s *Store, hash string, userID int64, lastUsed, expires time.Time) domain.Session {
	t.Helper()
	session := domain.Session{ID: "id-" + hash, UserID: userID, Name: "Safari · iPhone", CreatedAt: lastUsed, LastUsedAt: lastUsed, ExpiresAt: expires, IdleLimit: 90 * 24 * time.Hour}
	if err := s.PutSession(t.Context(), session, hash); err != nil {
		t.Fatalf("PutSession %s: %v", hash, err)
	}
	return session
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	live := putTestSession(t, s, "live", 42, now, now.Add(time.Hour))
	putTestSession(t, s, "stale", -7, now.Add(-time.Hour), now.Add(-time.Second))

	tests := []struct {
		name   string
		hash   string
		at     time.Time
		want   domain.Session
		wantOK bool
	}{
		{"live session", "live", now, live, true},
		{"expired session", "stale", now, domain.Session{}, false},
		{"unknown session", "missing", now, domain.Session{}, false},
		{"live session after its expiry", "live", now.Add(time.Hour), domain.Session{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok, err := s.Session(ctx, tt.hash, tt.at)
			if err != nil {
				t.Fatalf("Session: %v", err)
			}
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("Session = (%+v, %v), want (%+v, %v)", got, ok, tt.want, tt.wantOK)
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

func TestUserSessionsAreListedTouchedAndDeleted(t *testing.T) {
	ctx := t.Context()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	putTestSession(t, s, "phone", 42, now.Add(-2*time.Hour), now.Add(time.Hour))
	putTestSession(t, s, "laptop", 42, now.Add(-time.Hour), now.Add(time.Hour))
	putTestSession(t, s, "expired", 42, now.Add(-time.Hour), now)
	putTestSession(t, s, "neighbor", 7, now, now.Add(time.Hour))

	list := func(userID int64) []string {
		t.Helper()
		sessions, err := s.UserSessions(ctx, userID, now)
		if err != nil {
			t.Fatalf("UserSessions: %v", err)
		}
		var ids []string
		for _, session := range sessions {
			ids = append(ids, session.ID)
		}
		return ids
	}
	if got, want := list(42), []string{"id-laptop", "id-phone"}; !slices.Equal(got, want) {
		t.Fatalf("sessions = %v, want %v", got, want)
	}

	if err := s.TouchSession(ctx, "id-phone", now, now.Add(48*time.Hour)); err != nil {
		t.Fatalf("TouchSession: %v", err)
	}
	if got, want := list(42), []string{"id-phone", "id-laptop"}; !slices.Equal(got, want) {
		t.Errorf("sessions after a touch = %v, want %v", got, want)
	}
	if _, ok, err := s.Session(ctx, "phone", now.Add(24*time.Hour)); err != nil || !ok {
		t.Errorf("touched session a day later: ok=%v err=%v, want it extended", ok, err)
	}

	if deleted, err := s.DeleteSession(ctx, 42, "id-neighbor"); err != nil || deleted {
		t.Errorf("deleting another account's session = %v, %v, want refused", deleted, err)
	}
	if err := s.DeleteOtherSessions(ctx, 42, "id-phone"); err != nil {
		t.Fatalf("DeleteOtherSessions: %v", err)
	}
	if got, want := list(42), []string{"id-phone"}; !slices.Equal(got, want) {
		t.Errorf("sessions after signing the others out = %v, want %v", got, want)
	}
	if got, want := list(7), []string{"id-neighbor"}; !slices.Equal(got, want) {
		t.Errorf("another account's sessions = %v, want %v", got, want)
	}
	if deleted, err := s.DeleteSession(ctx, 42, "id-phone"); err != nil || !deleted {
		t.Errorf("DeleteSession = %v, %v, want deleted", deleted, err)
	}
}

// A browser signed in before the upgrade stays signed in, with its old end.
func TestSessionDevicesMigrationKeepsLiveSessions(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	expires := time.Now().Add(time.Hour).UTC().Truncate(time.Second)
	seedLegacyDB(t, path, migrationIndex(t, migrationSessionDevices), func(db *sql.DB) {
		mustExec(t, db, `INSERT INTO sessions(token_hash, user_id, expires_at) VALUES('a', 42, ?), ('b', 42, ?)`, formatTime(expires), formatTime(expires))
	})
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	a, okA, errA := s.Session(t.Context(), "a", time.Now())
	b, okB, errB := s.Session(t.Context(), "b", time.Now())
	if !okA || !okB || errA != nil || errB != nil {
		t.Fatalf("sessions after migration: %v %v, %v %v", okA, okB, errA, errB)
	}
	if a.UserID != 42 || !a.ExpiresAt.Equal(expires) || a.IdleLimit != 0 {
		t.Errorf("migrated session = %+v, want the same user and end", a)
	}
	if a.ID == "" || a.ID == b.ID {
		t.Errorf("migrated IDs = %q and %q, want distinct ones", a.ID, b.ID)
	}
}

// A database that predates the sessions table must gain it by migration.
func TestSessionsMigrationOnLegacyDatabase(t *testing.T) {
	path := t.TempDir() + "/legacy.db"
	seedLegacyDB(t, path, migrationIndex(t, migrationSessions), func(*sql.DB) {})
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	putTestSession(t, s, "h", 1, time.Now(), time.Now().Add(time.Hour))
}
