package webapp

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestLiveTokenRejectsOverlappingSessionsWithoutUpstreamCall(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/test"}`)
	var calls atomic.Int32
	h := newLiveTestHandler(t, true, "", &fakeGemini{transport: liveTransportFunc(func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		return gemini.transport.RoundTrip(r)
	})})
	if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
		t.Fatalf("first token: status %d", rec.Code)
	}
	if rec := postLiveToken(h, 42); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("overlapping token: status %d", rec.Code)
	} else if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 15*60 {
		t.Fatalf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
	if calls.Load() != 1 {
		t.Fatalf("upstream calls = %d, want 1", calls.Load())
	}
}

type liveTransportFunc func(*http.Request) (*http.Response, error)

func (f liveTransportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestLiveTokenUnauthenticatedCannotReserveOrMint(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"test"}`)
	h := newLiveTestHandler(t, true, "", gemini)
	rec := httptest.NewRecorder()
	h.handleLiveToken(rec, httptest.NewRequest(http.MethodPost, "/ui/api/live-token", nil))
	if rec.Code != http.StatusUnauthorized || gemini.gotBody != nil {
		t.Fatalf("unauthenticated status = %d, upstream request = %v", rec.Code, gemini.gotBody)
	}
	if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
		t.Errorf("the refused request held a place: status %d", rec.Code)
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

func TestLiveTokenCrossOriginCannotReserveOrMint(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"test"}`)
	h := newLiveTestHandler(t, true, "", gemini)
	req := httptest.NewRequest(http.MethodPost, "/ui/api/live-token", nil)
	signIn(h, req, 42)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	rejectCrossOrigin(http.HandlerFunc(h.handleLiveToken)).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden || gemini.gotBody != nil {
		t.Fatalf("cross-origin status = %d, upstream request = %v", rec.Code, gemini.gotBody)
	}
	if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
		t.Errorf("the refused request held a place: status %d", rec.Code)
	}
}
