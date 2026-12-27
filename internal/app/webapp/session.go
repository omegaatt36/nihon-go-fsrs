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

type SessionRepository interface {
	PutSession(ctx context.Context, session domain.Session, tokenHash string) error
	Session(ctx context.Context, tokenHash string, now time.Time) (session domain.Session, ok bool, err error)
	UserSessions(ctx context.Context, userID int64, now time.Time) ([]domain.Session, error)
	TouchSession(ctx context.Context, id string, at, expiresAt time.Time) error
	DeleteSession(ctx context.Context, userID int64, id string) (deleted bool, err error)
	DeleteOtherSessions(ctx context.Context, userID int64, keepID string) error
	PurgeSessions(ctx context.Context, now time.Time) error
}

type SessionStore struct {
	repo   SessionRepository
	stop   chan struct{}
	onTick func(now time.Time)
}

const (
	janitorInterval = 10 * time.Minute
	janitorTimeout  = 30 * time.Second
)

func NewSessionStore(repo SessionRepository) *SessionStore {
	return newSessionStoreWithJanitor(repo, janitorInterval, nil)
}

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

func (s *SessionStore) Close() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
}

type sessionTerms struct {
	length time.Duration
	renews bool
}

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

func (s *SessionStore) Session(ctx context.Context, cookie string) (domain.Session, bool) {
	session, ok, err := s.repo.Session(ctx, hashSessionID(cookie), time.Now())
	if err != nil {
		slog.WarnContext(ctx, "session lookup failed", "error", err)
		return domain.Session{}, false
	}
	return session, ok
}

func (s *SessionStore) Get(ctx context.Context, cookie string) (int64, bool) {
	session, ok := s.Session(ctx, cookie)
	return session.UserID, ok
}

const sessionTouchInterval = time.Hour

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

func (s *SessionStore) List(ctx context.Context, userID int64) ([]domain.Session, error) {
	return s.repo.UserSessions(ctx, userID, time.Now())
}

func (s *SessionStore) Revoke(ctx context.Context, userID int64, id string) (revoked bool, err error) {
	return s.repo.DeleteSession(ctx, userID, id)
}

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
