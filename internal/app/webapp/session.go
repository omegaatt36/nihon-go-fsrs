package webapp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// SessionRepository persists sessions so they survive restarts. It only ever
// sees the SHA-256 of a session cookie, so a leaked database cannot be replayed
// as a login. *sqlite.Store implements it.
type SessionRepository interface {
	PutSession(ctx context.Context, session domain.Session, tokenHash string) error
	Session(ctx context.Context, tokenHash string, now time.Time) (session domain.Session, ok bool, err error)
	UserSessions(ctx context.Context, userID int64, now time.Time) ([]domain.Session, error)
	TouchSession(ctx context.Context, id string, at, expiresAt time.Time) error
	DeleteSession(ctx context.Context, userID int64, id string) (deleted bool, err error)
	DeleteOtherSessions(ctx context.Context, userID int64, keepID string) error
	PurgeSessions(ctx context.Context, now time.Time) error
}

// SessionStore issues and resolves the session cookies handed out by the auth
// endpoints, so requests need not prove who they are again on every call.
type SessionStore struct {
	repo   SessionRepository
	stop   chan struct{}
	onTick func(now time.Time)
}

// The sweep only bounds table growth from never-revisited sessions; lookups
// already ignore expired rows, so a coarse interval is enough.
const (
	janitorInterval = 10 * time.Minute
	janitorTimeout  = 30 * time.Second
)

// NewSessionStore constructs a SessionStore and starts a background janitor
// that removes expired entries until Close is called.
func NewSessionStore(repo SessionRepository) *SessionStore {
	return newSessionStoreWithJanitor(repo, janitorInterval, nil)
}

// newSessionStoreWithJanitor lets tests pass a short interval and observe a sweep without
// sleeping. onTick runs after the purge on each sweep, driving out-of-store maintenance.
func newSessionStoreWithJanitor(repo SessionRepository, interval time.Duration, onTick func(time.Time)) *SessionStore {
	s := &SessionStore{repo: repo, stop: make(chan struct{}), onTick: onTick}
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

// sessionTerms say how long a new session lasts.
type sessionTerms struct {
	length time.Duration
	// renews makes length count from the last use instead of the sign-in.
	renews bool
}

// Issue starts a session for userID on the device called name and returns the
// cookie value that proves it.
func (s *SessionStore) Issue(ctx context.Context, userID int64, name string, terms sessionTerms) (string, error) {
	cookie, err := randomHex(32)
	if err != nil {
		return "", err
	}
	id, err := randomHex(8)
	if err != nil {
		return "", err
	}
	now := time.Now()
	session := domain.Session{ID: id, UserID: userID, Name: name, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(terms.length)}
	if terms.renews {
		session.IdleLimit = terms.length
	}
	if err := s.repo.PutSession(ctx, session, hashSessionID(cookie)); err != nil {
		return "", err
	}
	return cookie, nil
}

// Session returns the live session behind a cookie, or false when it is
// missing or expired. A storage failure also reads as "no session": failing
// closed.
func (s *SessionStore) Session(ctx context.Context, cookie string) (domain.Session, bool) {
	session, ok, err := s.repo.Session(ctx, hashSessionID(cookie), time.Now())
	if err != nil {
		slog.WarnContext(ctx, "session lookup failed", "error", err)
		return domain.Session{}, false
	}
	return session, ok
}

// Get returns the user behind a cookie, under the same rules as Session.
func (s *SessionStore) Get(ctx context.Context, cookie string) (int64, bool) {
	session, ok := s.Session(ctx, cookie)
	return session.UserID, ok
}

// sessionTouchInterval keeps reloads from writing on every page load.
const sessionTouchInterval = time.Hour

// Touch records that the app was opened with session, and reports whether that
// moved its end, so the caller can move the cookie's too.
func (s *SessionStore) Touch(ctx context.Context, session domain.Session) (extended bool) {
	now := time.Now()
	if now.Sub(session.LastUsedAt) < sessionTouchInterval {
		return false
	}
	expires := session.ExpiresAt
	if session.IdleLimit > 0 {
		expires = now.Add(session.IdleLimit)
	}
	if err := s.repo.TouchSession(ctx, session.ID, now, expires); err != nil {
		slog.WarnContext(ctx, "session renewal failed", "user_id", session.UserID, "error", err)
		return false
	}
	return session.IdleLimit > 0
}

// List returns userID's live sessions, the last used first.
func (s *SessionStore) List(ctx context.Context, userID int64) ([]domain.Session, error) {
	return s.repo.UserSessions(ctx, userID, time.Now())
}

// Revoke ends userID's session id at once; revoked is false when they have no
// such session.
func (s *SessionStore) Revoke(ctx context.Context, userID int64, id string) (revoked bool, err error) {
	return s.repo.DeleteSession(ctx, userID, id)
}

// RevokeOthers ends every session of userID except keepID.
func (s *SessionStore) RevokeOthers(ctx context.Context, userID int64, keepID string) error {
	return s.repo.DeleteOtherSessions(ctx, userID, keepID)
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashSessionID(id string) string {
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])
}
