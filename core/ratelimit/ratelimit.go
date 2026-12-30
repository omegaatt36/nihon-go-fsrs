// Package ratelimit counts requests per key in fixed windows, in memory.
package ratelimit

import (
	"sync"
	"time"
)

// Limiter is safe for concurrent use.
type Limiter struct {
	mu         sync.Mutex
	limit      int
	window     time.Duration
	maxKeys    int
	hits       map[string]windowCount
	nextExpiry time.Time
}

type windowCount struct {
	start time.Time
	n     int
}

// New allows limit requests per key in each window. With maxKeys live keys it refuses new
// ones, so strangers cannot fill the memory.
func New(limit int, window time.Duration, maxKeys int) *Limiter {
	return &Limiter{limit: limit, window: window, maxKeys: maxKeys, hits: make(map[string]windowCount)}
}

// Allow counts the request, and reports false once the key is over its limit.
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
