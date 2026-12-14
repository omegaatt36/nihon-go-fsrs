package webapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"time"
)

// SessionRepository persists sessions so they survive restarts. It only ever
// sees the SHA-256 of a session ID, so a leaked database cannot be replayed as
// a login. *sqlite.Store implements it.
type SessionRepository interface {
	PutSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error
	SessionUser(ctx context.Context, tokenHash string, now time.Time) (userID int64, ok bool, err error)
	PurgeSessions(ctx context.Context, now time.Time) error
}

// SessionStore issues and resolves the session IDs handed out by the auth
// endpoints, so requests need not re-verify the Telegram initData signature
// on every call.
type SessionStore struct {
	repo   SessionRepository
	ttl    time.Duration
	stop   chan struct{}
	onTick func(now time.Time)
}

// The sweep only bounds table growth from never-revisited sessions; lookups
// already ignore expired rows, so a coarse interval is enough.
const (
	janitorInterval = 10 * time.Minute
	janitorTimeout  = 30 * time.Second
)

// NewSessionStore constructs a SessionStore with the given TTL and starts a background
// janitor that removes expired entries until Close is called.
func NewSessionStore(repo SessionRepository, ttl time.Duration) *SessionStore {
	return newSessionStoreWithJanitor(repo, ttl, janitorInterval, nil)
}

// newSessionStoreWithJanitor lets tests pass a short interval and observe a sweep without
// sleeping. onTick runs after the purge on each sweep, driving out-of-store maintenance.
func newSessionStoreWithJanitor(repo SessionRepository, ttl, interval time.Duration, onTick func(time.Time)) *SessionStore {
	s := &SessionStore{repo: repo, ttl: ttl, stop: make(chan struct{}), onTick: onTick}
	go s.runJanitor(interval)
	return s
}

func (s *SessionStore) runJanitor(interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-s.stop:
			return
		case now := <-t.C:
			ctx, cancel := context.WithTimeout(context.Background(), janitorTimeout)
			if err := s.repo.PurgeSessions(ctx, now); err != nil {
				slog.Warn("session purge failed", "error", err)
			}
			cancel()
			if s.onTick != nil {
				s.onTick(now)
			}
		}
	}
}

// Close stops the janitor goroutine. Only the first call takes effect.
func (s *SessionStore) Close() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
}

// Put records userID under id with the store's TTL.
func (s *SessionStore) Put(ctx context.Context, id string, userID int64) error {
	return s.PutWithTTL(ctx, id, userID, s.ttl)
}

// PutWithTTL records userID under id with an explicit TTL, overriding the default.
// Guest sessions use it to expire after 7 days instead of the 24-hour default.
func (s *SessionStore) PutWithTTL(ctx context.Context, id string, userID int64, ttl time.Duration) error {
	return s.repo.PutSession(ctx, hashSessionID(id), userID, time.Now().Add(ttl))
}

// Get returns the userID for id, or false when the session is missing or
// expired. A storage failure also reads as "no session": failing closed.
func (s *SessionStore) Get(ctx context.Context, id string) (int64, bool) {
	userID, ok, err := s.repo.SessionUser(ctx, hashSessionID(id), time.Now())
	if err != nil {
		slog.WarnContext(ctx, "session lookup failed", "error", err)
		return 0, false
	}
	return userID, ok
}

// NewID returns a 32-byte random hex session ID.
func (s *SessionStore) NewID() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func hashSessionID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
