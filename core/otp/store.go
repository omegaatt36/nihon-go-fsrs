package otp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync"
	"time"
)

const Lifetime = 5 * time.Minute

const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

const codeLength = 8

type Codes interface {
	// PutCode replaces the code userID had pending.
	PutCode(ctx context.Context, codeHash string, userID int64, expiresAt time.Time) error
	// TakeCode removes a code, so it works once. ok is false when it is unknown, used
	// or expired at now.
	TakeCode(ctx context.Context, codeHash string, now time.Time) (userID int64, ok bool, err error)
}

type Store struct {
	codes Codes

	mu      sync.Mutex
	watched map[string]watch
}

type watch struct {
	userID    int64
	expires   time.Time
	onConsume func()
}

func New() *Store { return NewStore(&memoryCodes{codes: make(map[string]memoryCode)}) }

func NewStore(codes Codes) *Store {
	return &Store{codes: codes, watched: make(map[string]watch)}
}

func (s *Store) Issue(ctx context.Context, userID int64) (string, error) {
	var random [codeLength]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	var b strings.Builder
	for i, r := range random {
		if i == codeLength/2 {
			b.WriteByte('-')
		}
		b.WriteByte(alphabet[int(r)%len(alphabet)])
	}
	code := b.String()
	now := time.Now()
	expires := now.Add(Lifetime)
	if err := s.codes.PutCode(ctx, hash(code), userID, expires); err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, w := range s.watched {
		if !now.Before(w.expires) || w.userID == userID {
			delete(s.watched, k)
		}
	}
	s.watched[hash(code)] = watch{userID: userID, expires: expires}
	return code, nil
}

func (s *Store) Consume(ctx context.Context, code string) (userID int64, ok bool, err error) {
	key := hash(code)
	userID, ok, err = s.codes.TakeCode(ctx, key, time.Now())
	if err != nil || !ok {
		return 0, false, err
	}
	s.mu.Lock()
	w := s.watched[key]
	delete(s.watched, key)
	s.mu.Unlock()
	if w.onConsume != nil {
		go w.onConsume()
	}
	return userID, true, nil
}

// why: a login that beats this call has already consumed the code; the watcher must still fire, while a replaced/expired code must not
func (s *Store) OnConsume(code string, fn func()) {
	key := hash(code)
	s.mu.Lock()
	w, ok := s.watched[key]
	if ok {
		w.onConsume = fn
		s.watched[key] = w
	}
	s.mu.Unlock()
	if !ok {
		go fn()
	}
}

func hash(code string) string {
	code = strings.NewReplacer("-", "", " ", "", "O", "0", "I", "1", "L", "1").Replace(strings.ToUpper(code))
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

type memoryCodes struct {
	mu    sync.Mutex
	codes map[string]memoryCode
}

type memoryCode struct {
	userID  int64
	expires time.Time
}

func (m *memoryCodes) PutCode(_ context.Context, codeHash string, userID int64, expiresAt time.Time) error {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, c := range m.codes {
		if !now.Before(c.expires) || c.userID == userID {
			delete(m.codes, k)
		}
	}
	m.codes[codeHash] = memoryCode{userID: userID, expires: expiresAt}
	return nil
}

func (m *memoryCodes) TakeCode(_ context.Context, codeHash string, now time.Time) (int64, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.codes[codeHash]
	delete(m.codes, codeHash)
	return c.userID, ok && now.Before(c.expires), nil
}
