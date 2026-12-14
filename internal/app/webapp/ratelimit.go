package webapp

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// rateLimiter is a fixed-window counter per key with a bounded key set. When
// the set is full of live windows it denies new keys rather than growing, so a
// flood of distinct keys can neither exhaust memory nor evict honest ones.
type rateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	maxKeys int
	hits    map[string]windowCount
}

type windowCount struct {
	start time.Time
	n     int
}

func newRateLimiter(limit int, window time.Duration, maxKeys int) *rateLimiter {
	return &rateLimiter{limit: limit, window: window, maxKeys: maxKeys, hits: make(map[string]windowCount)}
}

func (l *rateLimiter) allow(key string, now time.Time) bool {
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
		for k, v := range l.hits {
			if now.Sub(v.start) >= l.window {
				delete(l.hits, k)
			}
		}
		if len(l.hits) >= l.maxKeys {
			return false
		}
	}
	l.hits[key] = windowCount{start: now, n: 1}
	return true
}

// clientKey identifies the caller for rate limiting. Behind a reverse proxy
// RemoteAddr is the proxy itself, so with trustForwardedFor the last
// X-Forwarded-For entry — the peer address the nearest proxy saw and appended —
// is used instead. Never enable it without a proxy: a direct client could then
// choose its own key. IPv6 callers share a limit per /64, the smallest block
// an attacker typically controls.
func clientKey(r *http.Request, trustForwardedFor bool) string {
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	ip := addr.Addr()
	if trustForwardedFor {
		if parts := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ","); len(parts) > 0 {
			if forwarded, err := netip.ParseAddr(strings.TrimSpace(parts[len(parts)-1])); err == nil {
				ip = forwarded
			}
		}
	}
	ip = ip.Unmap()
	if ip.Is6() {
		return netip.PrefixFrom(ip, 64).Masked().String()
	}
	return ip.String()
}
