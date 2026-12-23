package ai

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveGatesConcurrentSameUser(t *testing.T) {
	g := &liveGate{}
	now := time.Now()
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if g.reserve(42, now) == 0 {
				admitted.Add(1)
			}
		})
	}
	wg.Wait()
	if admitted.Load() != 1 || g.pending != 1 {
		t.Fatalf("admitted = %d, pending = %d; want 1 each", admitted.Load(), g.pending)
	}
}

func TestLiveGateFailureReleasesCapacityAndKeepsCooldown(t *testing.T) {
	g := &liveGate{}
	now := time.Now()
	if retry := g.reserve(42, now); retry != 0 {
		t.Fatalf("initial reservation rejected: %v", retry)
	}
	g.finish(42, false, now)
	if g.pending != 0 || len(g.issued) != 0 || !g.users[42].activeUntil.IsZero() {
		t.Fatal("failed mint retained a billable reservation")
	}
	if retry := g.reserve(42, now); retry != liveAttemptCooldown {
		t.Fatalf("failure cooldown = %v, want %v", retry, liveAttemptCooldown)
	}
	if retry := g.reserve(42, now.Add(liveAttemptCooldown)); retry != 0 {
		t.Fatalf("retry after cooldown rejected: %v", retry)
	}
}

func TestLiveGateGlobalActiveLimitAndSessionExpiry(t *testing.T) {
	g := &liveGate{}
	start := time.Now()
	for batch := range liveIssuanceLimit / liveActiveLimit {
		now := start.Add(time.Duration(batch) * liveSessionTTL)
		for i := range liveActiveLimit {
			id := int64(batch*liveActiveLimit + i + 1)
			if retry := g.reserve(id, now); retry != 0 {
				t.Fatalf("reserve %d: %v", id, retry)
			}
			g.finish(id, true, now)
		}
		if retry := g.reserve(999, now); retry <= 0 {
			t.Fatal("global active limit did not reject")
		}
	}
}

func TestLiveGateHourlyQuotaAndExpiry(t *testing.T) {
	g := &liveGate{}
	now := time.Now()
	// Simulate short, expired sessions without advancing the issuance window.
	for i := range liveIssuanceLimit {
		id := int64(i + 1)
		if retry := g.reserve(id, now); retry != 0 {
			t.Fatalf("reserve %d: %v", id, retry)
		}
		g.finish(id, true, now)
		state := g.users[id]
		state.activeUntil = now
		g.users[id] = state
	}
	if retry := g.reserve(999, now); retry != liveIssuanceWindow {
		t.Fatalf("hourly retry = %v, want %v", retry, liveIssuanceWindow)
	}
	if retry := g.reserve(999, now.Add(liveIssuanceWindow)); retry != 0 {
		t.Fatalf("expired quota still rejects: %v", retry)
	}
}

func TestLiveGatePendingMintConsumesHourlyQuota(t *testing.T) {
	g := &liveGate{}
	now := time.Now()
	for range liveIssuanceLimit - 1 {
		g.issued = append(g.issued, now)
	}
	if retry := g.reserve(42, now); retry != 0 {
		t.Fatalf("last quota slot rejected: %v", retry)
	}
	if retry := g.reserve(43, now); retry <= 0 {
		t.Fatal("concurrent mint bypassed the hourly quota")
	}
	g.finish(42, false, now)
	if retry := g.reserve(43, now); retry != 0 {
		t.Fatalf("failed mint did not release hourly quota: %v", retry)
	}
}

func TestLiveGateFailureFloodBoundsState(t *testing.T) {
	g := &liveGate{}
	now := time.Now()
	for i := range liveTrackedUsers {
		id := int64(i + 1)
		if g.reserve(id, now) != 0 {
			t.Fatalf("unexpected reservation rejection for %d", id)
		}
		g.finish(id, false, now)
	}
	if g.reserve(999, now) <= 0 || len(g.users) != liveTrackedUsers {
		t.Fatal("failed issuance flood grew state beyond its bound")
	}
	if retry := g.reserve(999, now.Add(liveAttemptCooldown)); retry != 0 || len(g.users) != 1 {
		t.Fatalf("expired cooldown state not reclaimed: retry %v, users %d", retry, len(g.users))
	}
}
