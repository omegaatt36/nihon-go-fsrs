package webapp

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestLiveTokenRejectsOverlappingSessionsWithoutUpstreamCall(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/test"}`)
	h := newLiveTestHandler(t, true, "", gemini)
	var calls atomic.Int32
	transport := h.live.client.Transport
	h.live.client.Transport = liveTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return transport.RoundTrip(r)
	})
	if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
		t.Fatalf("first token: status %d", rec.Code)
	}
	if rec := postLiveToken(h, 42); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("overlapping token: status %d", rec.Code)
	} else if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > int(liveSessionTTL/time.Second) {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
}

type liveTransportFunc func(*http.Request) (*http.Response, error)

func (f liveTransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLiveReservationsConcurrentSameUser(t *testing.T) {
	e := &liveEndpoint{}
	now := time.Now()
	var admitted atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if e.reserve(42, now) == 0 {
				admitted.Add(1)
			}
		})
	}
	wg.Wait()
	if admitted.Load() != 1 || e.pending != 1 {
		t.Fatalf("admitted = %d, pending = %d; want 1 each", admitted.Load(), e.pending)
	}
}

func TestLiveReservationFailureReleasesCapacityAndKeepsCooldown(t *testing.T) {
	e := &liveEndpoint{}
	now := time.Now()
	if retry := e.reserve(42, now); retry != 0 {
		t.Fatalf("initial reservation rejected: %v", retry)
	}
	e.finishReservation(42, false, now)
	if e.pending != 0 || len(e.issued) != 0 || !e.users[42].activeUntil.IsZero() {
		t.Fatal("failed mint retained a billable reservation")
	}
	if retry := e.reserve(42, now); retry != liveAttemptCooldown {
		t.Fatalf("failure cooldown = %v, want %v", retry, liveAttemptCooldown)
	}
	if retry := e.reserve(42, now.Add(liveAttemptCooldown)); retry != 0 {
		t.Fatalf("retry after cooldown rejected: %v", retry)
	}
}

func TestLiveReservationGlobalActiveLimitAndSessionExpiry(t *testing.T) {
	e := &liveEndpoint{}
	start := time.Now()
	for batch := range liveIssuanceLimit / liveActiveLimit {
		now := start.Add(time.Duration(batch) * liveSessionTTL)
		for i := range liveActiveLimit {
			id := int64(batch*liveActiveLimit + i + 1)
			if retry := e.reserve(id, now); retry != 0 {
				t.Fatalf("reserve %d: %v", id, retry)
			}
			e.finishReservation(id, true, now)
		}
		if retry := e.reserve(999, now); retry <= 0 {
			t.Fatal("global active limit did not reject")
		}
	}
}

func TestLiveTokenUnauthenticatedCannotReserveOrMint(t *testing.T) {
	h := newLiveTestHandler(t, true, "", newFakeGemini(t, http.StatusOK, `{"name":"test"}`))
	rec := httptest.NewRecorder()
	h.handleLiveToken(rec, httptest.NewRequest(http.MethodPost, "/ui/api/live-token", nil))
	if rec.Code != http.StatusUnauthorized || len(h.live.users) != 0 {
		t.Fatalf("unauthenticated status = %d, reservations = %d", rec.Code, len(h.live.users))
	}
}

func TestLiveReservationHourlyQuotaAndExpiry(t *testing.T) {
	e := &liveEndpoint{}
	now := time.Now()
	// Simulate short, expired sessions without advancing the issuance window.
	for i := range liveIssuanceLimit {
		id := int64(i + 1)
		if retry := e.reserve(id, now); retry != 0 {
			t.Fatalf("reserve %d: %v", id, retry)
		}
		e.finishReservation(id, true, now)
		state := e.users[id]
		state.activeUntil = now
		e.users[id] = state
	}
	if retry := e.reserve(999, now); retry != liveIssuanceWindow {
		t.Fatalf("hourly retry = %v, want %v", retry, liveIssuanceWindow)
	}
	if retry := e.reserve(999, now.Add(liveIssuanceWindow)); retry != 0 {
		t.Fatalf("expired quota still rejects: %v", retry)
	}
}

func TestLiveReservationPendingMintConsumesHourlyQuota(t *testing.T) {
	e := &liveEndpoint{}
	now := time.Now()
	for range liveIssuanceLimit - 1 {
		e.issued = append(e.issued, now)
	}
	if retry := e.reserve(42, now); retry != 0 {
		t.Fatalf("last quota slot rejected: %v", retry)
	}
	if retry := e.reserve(43, now); retry <= 0 {
		t.Fatal("concurrent mint bypassed the hourly quota")
	}
	e.finishReservation(42, false, now)
	if retry := e.reserve(43, now); retry != 0 {
		t.Fatalf("failed mint did not release hourly quota: %v", retry)
	}
}

func TestLiveTokenLimitsUseSessionIdentity(t *testing.T) {
	h := newLiveTestHandler(t, true, "", newFakeGemini(t, http.StatusOK, `{"name":"test"}`))
	if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
		t.Fatalf("user 42 status = %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/ui/api/live-token?user_id=43", nil)
	signIn(h, req, 42)
	rec := httptest.NewRecorder()
	h.handleLiveToken(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("query identity bypassed session limit: %d", rec.Code)
	}
	if rec := postLiveToken(h, 43); rec.Code != http.StatusOK {
		t.Fatalf("independent user blocked by user 42: %d", rec.Code)
	}
}

func TestLiveReservationFailureFloodBoundsState(t *testing.T) {
	e := &liveEndpoint{}
	now := time.Now()
	for i := range liveTrackedUsers {
		id := int64(i + 1)
		if e.reserve(id, now) != 0 {
			t.Fatalf("unexpected reservation rejection for %d", id)
		}
		e.finishReservation(id, false, now)
	}
	if e.reserve(999, now) <= 0 || len(e.users) != liveTrackedUsers {
		t.Fatal("failed issuance flood grew state beyond its bound")
	}
	if retry := e.reserve(999, now.Add(liveAttemptCooldown)); retry != 0 || len(e.users) != 1 {
		t.Fatalf("expired cooldown state not reclaimed: retry %v, users %d", retry, len(e.users))
	}
}

func TestLiveTokenCrossOriginCannotReserveOrMint(t *testing.T) {
	h := newLiveTestHandler(t, true, "", newFakeGemini(t, http.StatusOK, `{"name":"test"}`))
	req := httptest.NewRequest(http.MethodPost, "/ui/api/live-token", nil)
	signIn(h, req, 42)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	rejectCrossOrigin(http.HandlerFunc(h.handleLiveToken)).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || len(h.live.users) != 0 {
		t.Fatalf("cross-origin status = %d, reservations = %d", rec.Code, len(h.live.users))
	}
}
