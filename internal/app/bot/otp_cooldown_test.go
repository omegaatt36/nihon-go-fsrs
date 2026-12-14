package telegrambot

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOTPCooldownByUserAndExpiry(t *testing.T) {
	var cooldown otpCooldown
	now := time.Unix(100, 0)
	if !cooldown.allow(1, now) || cooldown.allow(1, now.Add(time.Second)) {
		t.Fatal("repeated request was not limited")
	}
	if !cooldown.allow(2, now) {
		t.Fatal("another user was limited")
	}
	if !cooldown.allow(1, now.Add(otpIssueInterval)) {
		t.Fatal("request after cooldown was denied")
	}
}

func TestOTPCooldownConcurrentRequests(t *testing.T) {
	var cooldown otpCooldown
	var accepted atomic.Int32
	var wg sync.WaitGroup
	now := time.Unix(100, 0)
	for range 50 {
		wg.Go(func() {
			if cooldown.allow(1, now) {
				accepted.Add(1)
			}
		})
	}
	wg.Wait()
	if got := accepted.Load(); got != 1 {
		t.Fatalf("accepted %d requests, want 1", got)
	}
}

func TestOTPCooldownBoundedAndReclaimsExpiredEntries(t *testing.T) {
	var cooldown otpCooldown
	now := time.Unix(100, 0)
	for id := range maxOTPCooldowns {
		if !cooldown.allow(int64(id), now) {
			t.Fatal("prematurely denied request")
		}
	}
	if cooldown.allow(maxOTPCooldowns, now) {
		t.Fatal("accepted request beyond capacity")
	}
	if !cooldown.allow(maxOTPCooldowns, now.Add(otpIssueInterval)) {
		t.Fatal("expired entries were not reclaimed")
	}
	if len(cooldown.last) != 1 {
		t.Fatalf("entries = %d, want 1", len(cooldown.last))
	}
}
