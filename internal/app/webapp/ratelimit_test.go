package webapp

import (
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
