package webapp

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// memorySessionRepo is the in-memory SessionRepository the handler tests run on;
// the SQLite implementation has its own tests in the sqlite package.
type memorySessionRepo struct {
	mu   sync.Mutex
	rows map[string]domain.Session
	err  error
}

// putSession stores a session whose cookie the test already knows.
func putSession(t *testing.T, s *SessionStore, cookie string, userID int64) {
	t.Helper()
	now := time.Now()
	session := domain.Session{ID: "id-" + cookie, UserID: userID, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour)}
	if err := s.repo.PutSession(t.Context(), session, hashSessionID(cookie)); err != nil {
		t.Fatalf("PutSession: %v", err)
	}
}

// startSession signs userID in on a device and returns its cookie.
func startSession(t *testing.T, s *SessionStore, userID int64) string {
	t.Helper()
	cookie, err := s.Issue(t.Context(), userID, "Chrome · Android", deviceSession)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	return cookie
}

func newMemorySessionRepo() *memorySessionRepo {
	return &memorySessionRepo{rows: make(map[string]domain.Session)}
}

func (r *memorySessionRepo) PutSession(_ context.Context, session domain.Session, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.rows[hash] = session
	return nil
}

func (r *memorySessionRepo) Session(_ context.Context, hash string, now time.Time) (domain.Session, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return domain.Session{}, false, r.err
	}
	session, ok := r.rows[hash]
	if !ok || !now.Before(session.ExpiresAt) {
		return domain.Session{}, false, nil
	}
	return session, true, nil
}

func (r *memorySessionRepo) UserSessions(_ context.Context, userID int64, now time.Time) ([]domain.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []domain.Session
	for _, session := range r.rows {
		if session.UserID == userID && now.Before(session.ExpiresAt) {
			out = append(out, session)
		}
	}
	slices.SortFunc(out, func(a, b domain.Session) int {
		return cmp.Or(b.LastUsedAt.Compare(a.LastUsedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, r.err
}

func (r *memorySessionRepo) TouchSession(_ context.Context, id string, at, expiresAt time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, session := range r.rows {
		if session.ID == id {
			session.LastUsedAt, session.ExpiresAt = at, expiresAt
			r.rows[hash] = session
		}
	}
	return r.err
}

func (r *memorySessionRepo) DeleteSession(_ context.Context, userID int64, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := len(r.rows)
	maps.DeleteFunc(r.rows, func(_ string, session domain.Session) bool { return session.UserID == userID && session.ID == id })
	return len(r.rows) < before, r.err
}

func (r *memorySessionRepo) DeleteOtherSessions(_ context.Context, userID int64, keepID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.rows, func(_ string, session domain.Session) bool { return session.UserID == userID && session.ID != keepID })
	return r.err
}

func (r *memorySessionRepo) PurgeSessions(_ context.Context, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.rows, func(_ string, session domain.Session) bool { return !now.Before(session.ExpiresAt) })
	return nil
}

func (r *memorySessionRepo) has(hash string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.rows[hash]
	return ok
}

// age moves a session's last use and end into the past.
func (r *memorySessionRepo) age(cookie string, by time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	session := r.rows[hashSessionID(cookie)]
	session.LastUsedAt, session.ExpiresAt = session.LastUsedAt.Add(-by), session.ExpiresAt.Add(-by)
	r.rows[hashSessionID(cookie)] = session
}

func TestSessionStoreExpiry(t *testing.T) {
	s := NewSessionStore(newMemorySessionRepo())
	defer s.Close()

	live := startSession(t, s, 42)
	if got, ok := s.Get(t.Context(), live); !ok || got != 42 {
		t.Fatalf("Get live session: got (%d, %v), want (42, true)", got, ok)
	}

	expired, err := s.Issue(t.Context(), 42, "", sessionTerms{length: -time.Second})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if _, ok := s.Get(t.Context(), expired); ok {
		t.Fatal("Get on expired session: got ok=true, want false")
	}
}

// Opening the app keeps a device signed in, but never a session that has to end.
func TestSessionStoreTouch(t *testing.T) {
	tests := []struct {
		name  string
		terms sessionTerms
		idle  time.Duration
		// wantEnd is how far from now the session should end afterwards.
		wantEnd      time.Duration
		wantExtended bool
	}{
		{"a device in use renews", deviceSession, 30 * 24 * time.Hour, deviceSession.length, true},
		{"a reload minutes later writes nothing", deviceSession, time.Minute, deviceSession.length - time.Minute, false},
		{"a Telegram session keeps its end", telegramSession, 5 * time.Hour, telegramSession.length - 5*time.Hour, false},
		{"a guest session keeps its end", guestSession, 5 * time.Hour, guestSession.length - 5*time.Hour, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMemorySessionRepo()
			s := NewSessionStore(repo)
			defer s.Close()
			cookie, err := s.Issue(t.Context(), 1, "", tt.terms)
			if err != nil {
				t.Fatalf("Issue: %v", err)
			}
			repo.age(cookie, tt.idle)
			session, ok := s.Session(t.Context(), cookie)
			if !ok {
				t.Fatal("session is gone")
			}
			if got := s.Touch(t.Context(), session); got != tt.wantExtended {
				t.Errorf("Touch = %v, want %v", got, tt.wantExtended)
			}
			session, _ = s.Session(t.Context(), cookie)
			if got := time.Until(session.ExpiresAt); (got - tt.wantEnd).Abs() > time.Minute {
				t.Errorf("session ends in %v, want about %v", got, tt.wantEnd)
			}
		})
	}
}

// A read of the table must not yield usable cookies.
func TestSessionStorePersistsOnlyTheHash(t *testing.T) {
	repo := newMemorySessionRepo()
	s := NewSessionStore(repo)
	defer s.Close()

	cookie := startSession(t, s, 1)
	if repo.has(cookie) {
		t.Error("raw cookie was persisted")
	}
	if !repo.has(hashSessionID(cookie)) {
		t.Error("hashed cookie was not persisted")
	}
	if session, _ := s.Session(t.Context(), cookie); session.ID == cookie || session.ID == hashSessionID(cookie) {
		t.Error("the ID shown in lists gives the cookie away")
	}
}

func TestSessionStoreFailsClosed(t *testing.T) {
	repo := newMemorySessionRepo()
	s := NewSessionStore(repo)
	defer s.Close()

	cookie := startSession(t, s, 1)
	repo.err = errors.New("disk on fire")
	if _, ok := s.Get(t.Context(), cookie); ok {
		t.Error("Get answered ok while the repository was failing")
	}
	if _, err := s.Issue(t.Context(), 1, "", deviceSession); err == nil {
		t.Error("Issue swallowed the repository error")
	}
}

// The janitor exists for expired rows no caller ever revisits again.
func TestSessionStoreJanitor(t *testing.T) {
	repo := newMemorySessionRepo()
	s := newSessionStoreWithJanitor(repo, 20*time.Millisecond, nil)
	defer s.Close()

	cookie, err := s.Issue(t.Context(), 7, "", sessionTerms{length: 20 * time.Millisecond})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !repo.has(hashSessionID(cookie)) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("janitor did not purge expired session within timeout")
}

// Server.Stop and deferred cleanup can both call Close on the same store.
func TestSessionStoreCloseIdempotent(t *testing.T) {
	s := NewSessionStore(newMemorySessionRepo())
	s.Close()
	s.Close()
}
