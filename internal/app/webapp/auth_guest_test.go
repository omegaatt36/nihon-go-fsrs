package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// Non-dev mode with a real botToken exercises the initData-HMAC arm the way
// a real request would. The empty allowlist is fine: every case exits first.
func newAuthTestHandler(t *testing.T, guestEnabled bool, botToken string) *Handler {
	t.Helper()
	quiz := practice.NewQuiz(domain.All)
	allowlist := NewAllowlist("")
	if !guestEnabled {
		allowlist = NewAllowlist("111")
	}
	h, err := newHandler(Params{Quizzes: practice.Quizzes{Kana: quiz}, BotToken: botToken, Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo())})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	return h
}

// Seven-day guest session TTL, emitted as the cookie's Max-Age in seconds.
const maxAgeGuestSession = 7 * 24 * 60 * 60

func TestHandleAuthGuest(t *testing.T) {
	t.Run("guest mint succeeds", func(t *testing.T) {
		h := newAuthTestHandler(t, true, "")

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?guest=true", nil)
		h.handleAuth(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200 (a guest session is issued), body: %s", rec.Code, rec.Body.String())
		}
		var resp AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode AuthResponse: %v, body: %s", err, rec.Body.String())
		}
		if !resp.Authorized || resp.Nickname != "guest" {
			t.Errorf("AuthResponse = %+v, want {Authorized:true, Nickname:\"guest\"}", resp)
		}

		cookies := rec.Result().Cookies()
		var sess *http.Cookie
		for _, c := range cookies {
			if c.Name == sessionCookieName {
				sess = c
				break
			}
		}
		if sess == nil {
			t.Fatalf("no %q cookie in Set-Cookie headers %v", sessionCookieName, rec.Result().Header.Values("Set-Cookie"))
		}
		if sess.Path != "/" {
			t.Errorf("cookie Path = %q, want \"/\"", sess.Path)
		}
		if !sess.HttpOnly {
			t.Errorf("cookie HttpOnly = false, want true")
		}
		if sess.MaxAge != maxAgeGuestSession {
			t.Errorf("cookie MaxAge = %d, want %d (7-day guest TTL)", sess.MaxAge, maxAgeGuestSession)
		}

		uid, ok := h.sessions.Get(t.Context(), sess.Value)
		if !ok {
			t.Fatalf("sessions.Get(%q) = not-found; guest session was not persisted in the SessionStore", sess.Value)
		}
		if uid >= 0 {
			t.Errorf("guest userID = %d, want a negative value in [-2147483648, -1]", uid)
		}
		if uid < -2147483648 || uid > -1 {
			t.Errorf("guest userID = %d, want within [-2147483648, -1]", uid)
		}
	})

	t.Run("guest flag unset behaves as before", func(t *testing.T) {
		h := newAuthTestHandler(t, false, "")

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?guest=true", nil)
		h.handleAuth(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400 (guest minting off behaves exactly as today: handleAuth returns 400 for missing init_data), body: %s", rec.Code, rec.Body.String())
		}

		var resp AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode AuthResponse: %v, body: %s", err, rec.Body.String())
		}
		if resp.Authorized {
			t.Errorf("Authorized = true, want false (guest minting off: exactly as today)")
		}
		if resp.Error != "missing init_data" {
			t.Errorf("Error = %q, want \"missing init_data\" (exactly as today, read against the current handleAuth source)", resp.Error)
		}
	})

	t.Run("init_data takes precedence", func(t *testing.T) {
		// A non-empty botToken so the initData-HMAC arm is actually entered
		// the way a real request would (the empty-botToken edge is not the
		// arm this asserts precedence over).
		h := newAuthTestHandler(t, true, "nonempty-bot-token")

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?guest=true", nil)
		req.Header.Set(initDataHeader, "bogus")
		h.handleAuth(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (the existing initData-HMAC arm fires and must not interact with the guest arm), body: %s", rec.Code, rec.Body.String())
		}

		var resp AuthResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode AuthResponse: %v, body: %s", err, rec.Body.String())
		}
		if resp.Authorized {
			t.Errorf("Authorized = true, want false (unvalidated init_data must not authorize)")
		}
		if resp.Error != "invalid authentication" {
			t.Errorf("Error = %q, want \"invalid authentication\" (the existing Telegram arm's error wording)", resp.Error)
		}
	})
}

// Guest sessions are free to mint, so one client may only open a handful per window.
func TestGuestMintIsRateLimitedPerClient(t *testing.T) {
	h := newAuthTestHandler(t, true, "")

	mint := func(remote string) int {
		req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?guest=true", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.handleAuth(rec, req)
		return rec.Code
	}

	for i := range guestMintsPerWindow {
		if got := mint("203.0.113.9:1000"); got != http.StatusOK {
			t.Fatalf("mint %d status = %d, want 200", i+1, got)
		}
	}
	if got := mint("203.0.113.9:2000"); got != http.StatusTooManyRequests {
		t.Errorf("mint past the limit status = %d, want 429 (a new source port is still the same client)", got)
	}
	if got := mint("203.0.113.10:1000"); got != http.StatusOK {
		t.Errorf("another client status = %d, want 200", got)
	}
}
