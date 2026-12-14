package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	l := newRateLimiter(2, time.Hour, 2)

	for i := range 2 {
		if !l.allow("a", now) {
			t.Fatalf("hit %d within the limit was denied", i+1)
		}
	}
	if l.allow("a", now.Add(time.Minute)) {
		t.Error("third hit inside the window was allowed")
	}
	if !l.allow("b", now) {
		t.Fatal("a second key was denied while the table had room")
	}
	if l.allow("c", now.Add(time.Minute)) {
		t.Error("a new key was admitted into a full table of live windows")
	}
	if !l.allow("a", now.Add(time.Hour)) {
		t.Error("window did not reset after it elapsed")
	}
	if !l.allow("c", now.Add(time.Hour)) {
		t.Error("expired windows were not swept to admit a new key")
	}
}

func TestClientKey(t *testing.T) {
	tests := []struct {
		name       string
		remote     string
		forwarded  []string
		trustProxy bool
		want       string
	}{
		{"direct peer", "203.0.113.9:5000", nil, false, "203.0.113.9"},
		{"forwarded header ignored without a proxy", "203.0.113.9:5000", []string{"198.51.100.1"}, false, "203.0.113.9"},
		{"last forwarded entry wins behind a proxy", "10.0.0.1:5000", []string{"6.6.6.6, 198.51.100.7"}, true, "198.51.100.7"},
		{"spread over several header lines", "10.0.0.1:5000", []string{"6.6.6.6", "198.51.100.7"}, true, "198.51.100.7"},
		{"garbage forwarded value falls back to the peer", "10.0.0.1:5000", []string{"nonsense"}, true, "10.0.0.1"},
		{"ipv6 collapses to its /64", "[2001:db8:1:2:aaaa:bbbb:cccc:dddd]:5000", nil, false, "2001:db8:1:2::/64"},
		{"ipv4-mapped ipv6 is a plain ipv4", "[::ffff:203.0.113.9]:5000", nil, false, "203.0.113.9"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/ui/api/auth", nil)
			req.RemoteAddr = tt.remote
			for _, v := range tt.forwarded {
				req.Header.Add("X-Forwarded-For", v)
			}
			if got := clientKey(req, tt.trustProxy); got != tt.want {
				t.Errorf("clientKey = %q, want %q", got, tt.want)
			}
		})
	}
}
