// Package otp issues and checks one-time sign-in codes.
package otp

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"sync"
	"time"
)

const (
	lifetime   = 5 * time.Minute
	maxPending = 10000
)

type entry struct {
	userID    int64
	expires   time.Time
	onConsume func()
}

// Store holds short-lived, single-use browser login codes in memory.
type Store struct {
	mu    sync.Mutex
	codes map[string]entry
}

func New() *Store { return &Store{codes: make(map[string]entry)} }

func (s *Store) Issue(userID int64) (string, error) {
	var secret [16]byte
	if _, err := rand.Read(secret[:]); err != nil {
		return "", err
	}
	code := base64.RawURLEncoding.EncodeToString(secret[:])
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range s.codes {
		if !now.Before(v.expires) || v.userID == userID {
			delete(s.codes, k)
		}
	}
	if len(s.codes) >= maxPending {
		return "", errors.New("too many pending login codes")
	}
	s.codes[code] = entry{userID: userID, expires: now.Add(lifetime)}
	return code, nil
}

func (s *Store) Consume(code string) (int64, bool) {
	s.mu.Lock()
	v, ok := s.codes[code]
	if ok {
		delete(s.codes, code)
	}
	s.mu.Unlock()
	if !ok || !time.Now().Before(v.expires) {
		return 0, false
	}
	if v.onConsume != nil {
		go v.onConsume()
	}
	return v.userID, true
}

// OnConsume runs fn once, in its own goroutine, when code is consumed. It also
// runs when code is already gone: a login fast enough to beat this call has
// consumed it, and the caller still owes the same follow-up. A code replaced or
// expired before it was used never fires.
func (s *Store) OnConsume(code string, fn func()) {
	s.mu.Lock()
	v, ok := s.codes[code]
	if ok {
		v.onConsume = fn
		s.codes[code] = v
	}
	s.mu.Unlock()
	if !ok {
		go fn()
	}
}
