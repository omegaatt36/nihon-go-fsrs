package webapp

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
)

func TestOTPLoginIssuesSessionOnce(t *testing.T) {
	h := newGuestTestHandler(t, true)
	h.devMode = true
	h.otp = otp.New()
	code, err := h.otp.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	login := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/ui/api/auth/otp", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		h.handleOTP(rec, req)
		return rec
	}
	first := login()
	if first.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", first.Code, first.Body.String())
	}
	cookies := first.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v", cookies)
	}
	req := httptest.NewRequest(http.MethodGet, "/ui/home", nil)
	req.AddCookie(cookies[0])
	if id, ok := h.sessionUserID(req); !ok || id != 42 {
		t.Fatalf("session = %d, %v", id, ok)
	}
	if got := login().Code; got != http.StatusForbidden {
		t.Fatalf("replay status = %d", got)
	}
}

func TestDevModeRequiresAuthentication(t *testing.T) {
	h := newGuestTestHandler(t, true)
	h.devMode = true
	rec := httptest.NewRecorder()
	if _, ok := h.requireAuth(rec, httptest.NewRequest(http.MethodGet, "/ui/home", nil)); ok {
		t.Fatal("unauthenticated dev request accepted")
	}
}

func TestEmptyBotTokenCannotAuthenticate(t *testing.T) {
	data := makeInitData(t, "", 42, "user", time.Now())
	if _, err := ValidateTelegramInitData(data, "", time.Hour); err == nil {
		t.Fatal("empty token accepted")
	}
}

func authenticatedTestRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "test-session"})
	return req
}

func TestOTPRejectsDisallowedIdentity(t *testing.T) {
	h := newGuestTestHandler(t, false)
	h.otp = otp.New()
	code, err := h.otp.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	req := httptest.NewRequest(http.MethodPost, "/ui/api/auth/otp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleOTP(rec, req)
	if rec.Code != http.StatusForbidden || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("status = %d, cookies = %v", rec.Code, rec.Result().Cookies())
	}
}

func TestEmbeddedOTPSession(t *testing.T) {
	h := newGuestTestHandler(t, true)
	h.devMode = false
	h.otp = otp.New()
	code, err := h.otp.Issue(t.Context(), 42)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]string{"code": code})
	req := httptest.NewRequest(http.MethodPost, "/ui/api/auth/otp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Nihongo-Embedded", "1")
	rec := httptest.NewRecorder()
	h.handleOTP(rec, req)
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("status %d, got %d cookies", rec.Code, len(cookies))
	}
	c := cookies[0]
	if !c.Partitioned || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteNoneMode || c.Path != "/" {
		t.Fatal("expected a secure partitioned cross-site session cookie")
	}
	home := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
	home.AddCookie(c)
	if id, ok := h.sessionUserID(home); !ok || id != 42 {
		t.Fatalf("session = %d, %v", id, ok)
	}
}
