// Package otp issues and checks one-time sign-in codes.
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

// Lifetime is how long a code can be used after it was issued.
const Lifetime = 5 * time.Minute

// alphabet is Crockford's base32: no I, L, O or U, which are easy to misread
// when a code is typed from one screen into another.
const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// codeLength gives 40 random bits, far beyond guessing within Lifetime.
const codeLength = 8

// Codes keeps pending codes by the hash of the code.
type Codes interface {
	// PutCode stores a code for userID, replacing the one they had pending.
	PutCode(ctx context.Context, codeHash string, userID int64, expiresAt time.Time) error
	// TakeCode removes a code and returns its user; ok is false when it is
	// unknown, already used or expired at now.
	TakeCode(ctx context.Context, codeHash string, now time.Time) (userID int64, ok bool, err error)
}

// Store issues short-lived, single-use sign-in codes.
type Store struct {
	codes Codes

	mu sync.Mutex
	// watched holds the codes this process issued, so it can say when one is
	// used. A code another process issued works too, unwatched.
	watched map[string]watch
}

type watch struct {
	userID    int64
	expires   time.Time
	onConsume func()
}

// New returns a Store that keeps its codes in memory.
func New() *Store { return NewStore(&memoryCodes{codes: make(map[string]memoryCode)}) }

// NewStore returns a Store that keeps its codes in codes, where other
// processes may add to them.
func NewStore(codes Codes) *Store {
	return &Store{codes: codes, watched: make(map[string]watch)}
}

// Issue creates a code for userID, such as "7K3M-9QXD", and voids the one they
// had before.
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

// Consume uses up a code as the learner typed it, in any case and with or
// without the dash. ok is false when it is not valid (any more).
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

// OnConsume runs fn once, in its own goroutine, when a code this Store issued
// is consumed. It also runs when code is already gone: a login fast enough to
// beat this call has consumed it, and the caller still owes the same
// follow-up. A code replaced or expired before it was used never fires.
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

// hash is the stored form of a code. Codes are case-insensitive, and the
// letters the alphabet leaves out count as the digits they look like.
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
