package ratelimit

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	l := New(2, time.Hour, 2)

	for i := range 2 {
		if !l.Allow("a", now) {
			t.Fatalf("hit %d within the limit was denied", i+1)
		}
	}
	if l.Allow("a", now.Add(time.Minute)) {
		t.Error("third hit inside the window was allowed")
	}
	if !l.Allow("b", now) {
		t.Fatal("a second key was denied while the table had room")
	}
	if l.Allow("c", now.Add(time.Minute)) {
		t.Error("a new key was admitted into a full table of live windows")
	}
	if !l.Allow("a", now.Add(time.Hour)) {
		t.Error("window did not reset after it elapsed")
	}
	if !l.Allow("c", now.Add(time.Hour)) {
		t.Error("expired windows were not swept to admit a new key")
	}
}
