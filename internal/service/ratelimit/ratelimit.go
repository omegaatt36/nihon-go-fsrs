// Package ratelimit counts requests per key in fixed windows.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter is a fixed-window counter per key with a bounded key set. When
// the set is full of live windows it denies new keys rather than growing, so a
// flood of distinct keys can neither exhaust memory nor evict honest ones.
type Limiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	maxKeys int
	hits    map[string]windowCount
	// A renewed window can leave this bound early, but never too late.
	nextExpiry time.Time
}

type windowCount struct {
	start time.Time
	n     int
}

// New allows limit hits per key and window, for at most maxKeys keys at once.
func New(limit int, window time.Duration, maxKeys int) *Limiter {
	return &Limiter{limit: limit, window: window, maxKeys: maxKeys, hits: make(map[string]windowCount)}
}

// Allow counts one hit for key, or reports that its window is used up.
func (l *Limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.hits[key]
	if ok && now.Sub(c.start) < l.window {
		if c.n >= l.limit {
			return false
		}
		c.n++
		l.hits[key] = c
		return true
	}
	if !ok && len(l.hits) >= l.maxKeys {
		if now.Before(l.nextExpiry) {
			return false
		}
		l.nextExpiry = time.Time{}
		for k, v := range l.hits {
			if now.Sub(v.start) >= l.window {
				delete(l.hits, k)
				continue
			}
			l.trackExpiry(v.start)
		}
		if len(l.hits) >= l.maxKeys {
			return false
		}
	}
	l.trackExpiry(now)
	l.hits[key] = windowCount{start: now, n: 1}
	return true
}

func (l *Limiter) trackExpiry(start time.Time) {
	expiry := start.Add(l.window)
	if l.nextExpiry.IsZero() || expiry.Before(l.nextExpiry) {
		l.nextExpiry = expiry
	}
}
