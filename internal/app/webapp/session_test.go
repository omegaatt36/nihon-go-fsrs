package webapp

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// memorySessionRepo is the in-memory SessionRepository the handler tests run on;
// the SQLite implementation has its own tests in the sqlite package.
type memorySessionRepo struct {
	mu   sync.Mutex
	rows map[string]memorySession
	err  error
}

type memorySession struct {
	userID    int64
	expiresAt time.Time
}

func putSession(t *testing.T, s *SessionStore, id string, userID int64) {
	t.Helper()
	if err := s.Put(t.Context(), id, userID); err != nil {
		t.Fatalf("Put session: %v", err)
	}
}

func newMemorySessionRepo() *memorySessionRepo {
	return &memorySessionRepo{rows: make(map[string]memorySession)}
}

func (r *memorySessionRepo) PutSession(_ context.Context, hash string, userID int64, expiresAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.rows[hash] = memorySession{userID, expiresAt}
	return nil
}

func (r *memorySessionRepo) SessionUser(_ context.Context, hash string, now time.Time) (int64, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return 0, false, r.err
	}
	row, ok := r.rows[hash]
	if !ok || !now.Before(row.expiresAt) {
		return 0, false, nil
	}
	return row.userID, true, nil
}

func (r *memorySessionRepo) PurgeSessions(_ context.Context, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, row := range r.rows {
		if !now.Before(row.expiresAt) {
			delete(r.rows, k)
		}
	}
	return nil
}

func (r *memorySessionRepo) has(hash string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.rows[hash]
	return ok
}

func TestSessionStoreExpiry(t *testing.T) {
	s := newSessionStoreWithJanitor(newMemorySessionRepo(), time.Hour, time.Hour, nil)
	defer s.Close()

	live, _ := s.NewID()
	if err := s.Put(t.Context(), live, 42); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if got, ok := s.Get(t.Context(), live); !ok || got != 42 {
		t.Fatalf("Get live session: got (%d, %v), want (42, true)", got, ok)
	}

	expired, _ := s.NewID()
	if err := s.PutWithTTL(t.Context(), expired, 42, -time.Second); err != nil {
		t.Fatalf("PutWithTTL: %v", err)
	}
	if _, ok := s.Get(t.Context(), expired); ok {
		t.Fatal("Get on expired session: got ok=true, want false")
	}
}

// A read of the table must not yield usable cookies.
func TestSessionStorePersistsOnlyTheHash(t *testing.T) {
	repo := newMemorySessionRepo()
	s := NewSessionStore(repo, time.Hour)
	defer s.Close()

	id, _ := s.NewID()
	if err := s.Put(t.Context(), id, 1); err != nil {
		t.Fatalf("Put: %v", err)
	}
	if repo.has(id) {
		t.Error("raw session ID was persisted")
	}
	if !repo.has(hashSessionID(id)) {
		t.Error("hashed session ID was not persisted")
	}
}

func TestSessionStoreFailsClosed(t *testing.T) {
	repo := newMemorySessionRepo()
	s := NewSessionStore(repo, time.Hour)
	defer s.Close()

	id, _ := s.NewID()
	if err := s.Put(t.Context(), id, 1); err != nil {
		t.Fatalf("Put: %v", err)
	}
	repo.err = errors.New("disk on fire")
	if _, ok := s.Get(t.Context(), id); ok {
		t.Error("Get answered ok while the repository was failing")
	}
	if err := s.Put(t.Context(), id, 1); err == nil {
		t.Error("Put swallowed the repository error")
	}
}

// The janitor exists for expired rows no caller ever revisits again.
func TestSessionStoreJanitor(t *testing.T) {
	repo := newMemorySessionRepo()
	// Sub-second TTL and interval so at least one sweep cycle fits the budget.
	s := newSessionStoreWithJanitor(repo, 20*time.Millisecond, 20*time.Millisecond, nil)
	defer s.Close()

	id, _ := s.NewID()
	if err := s.Put(t.Context(), id, 7); err != nil {
		t.Fatalf("Put: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !repo.has(hashSessionID(id)) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("janitor did not purge expired session within timeout")
}

// Server.Stop and deferred cleanup can both call Close on the same store.
func TestSessionStoreCloseIdempotent(t *testing.T) {
	s := newSessionStoreWithJanitor(newMemorySessionRepo(), time.Hour, time.Hour, nil)
	s.Close()
	s.Close()
}
