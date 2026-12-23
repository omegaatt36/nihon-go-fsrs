package webapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
)

func devicesRequest(t *testing.T, h *Handler, cookie string, form url.Values) (int, devicesView) {
	t.Helper()
	rec := httptest.NewRecorder()
	if form == nil {
		req := httptest.NewRequest(http.MethodGet, "/ui/api/devices", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
		h.handleDevices(rec, req)
	} else {
		req := httptest.NewRequest(http.MethodPost, "/ui/api/devices", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
		h.handleDevicesSave(rec, req)
	}
	var envelope struct {
		View string
		Data devicesView
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return rec.Code, envelope.Data
}

func TestDevicesListsAndRevokesOnlyTheLearnersOwn(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	phone := startSession(t, h.sessions, 42)
	laptop := startSession(t, h.sessions, 42)
	neighbor := startSession(t, h.sessions, 7)

	status, view := devicesRequest(t, h, phone, nil)
	if status != http.StatusOK || len(view.Devices) != 2 {
		t.Fatalf("devices = %d %+v, want this account's two", status, view)
	}
	var currents int
	var other string
	for _, d := range view.Devices {
		if d.Current {
			currents++
		} else {
			other = d.ID
		}
	}
	if currents != 1 {
		t.Fatalf("%d devices are marked current, want 1", currents)
	}

	neighborSession, _ := h.sessions.Session(t.Context(), neighbor)
	if status, _ := devicesRequest(t, h, phone, url.Values{"action": {"revoke"}, "id": {neighborSession.ID}}); status != http.StatusNotFound {
		t.Errorf("revoking another account's device = %d, want 404", status)
	}
	if _, ok := h.sessions.Get(t.Context(), neighbor); !ok {
		t.Error("another account was signed out")
	}

	if status, view := devicesRequest(t, h, phone, url.Values{"action": {"revoke"}, "id": {other}}); status != http.StatusOK || len(view.Devices) != 1 {
		t.Errorf("revoke = %d %+v, want one device left", status, view)
	}
	if _, ok := h.sessions.Get(t.Context(), laptop); ok {
		t.Error("the revoked device is still signed in")
	}
}

func TestDevicesRevokeOthersKeepsTheOneAsking(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	phone := startSession(t, h.sessions, 42)
	laptop := startSession(t, h.sessions, 42)
	if status, view := devicesRequest(t, h, phone, url.Values{"action": {"revoke_others"}}); status != http.StatusOK || len(view.Devices) != 1 || !view.Devices[0].Current {
		t.Fatalf("revoke_others = %d %+v, want only this device", status, view)
	}
	if _, ok := h.sessions.Get(t.Context(), laptop); ok {
		t.Error("the other device is still signed in")
	}
}

func TestSignOutEndsTheSessionAndClearsTheCookie(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	cookie := startSession(t, h.sessions, 42)
	req := httptest.NewRequest(http.MethodPost, "/ui/api/auth/sign-out", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	h.handleSignOut(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("sign out = %d, want 204", rec.Code)
	}
	if got := sessionCookie(t, rec); got.MaxAge >= 0 || got.Value != "" {
		t.Errorf("cookie = %+v, want it deleted", got)
	}
	if _, ok := h.sessions.Get(t.Context(), cookie); ok {
		t.Error("a copy of the cookie still signs in")
	}
}

func TestSigningInAgainEndsTheReplacedSession(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	h.localUserID = 42
	old := startSession(t, h.sessions, 42)
	req := httptest.NewRequest(http.MethodPost, "/ui/api/auth?local=true", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: old})
	rec := httptest.NewRecorder()
	h.handleAuth(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("sign in = %d", rec.Code)
	}
	if _, ok := h.sessions.Get(t.Context(), old); ok {
		t.Error("the replaced session lives on with no browser holding it")
	}
	if got := sessionCookie(t, rec); got.MaxAge != int(deviceSession.length.Seconds()) {
		t.Errorf("cookie lasts %d seconds, want the device session's %v", got.MaxAge, deviceSession.length)
	}
}

func TestBootstrapRenewsTheDeviceCookie(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	repo := newMemorySessionRepo()
	h.sessions = NewSessionStore(repo)
	t.Cleanup(h.sessions.Close)
	cookie := startSession(t, h.sessions, 42)
	repo.age(cookie, 60*24*time.Hour)

	req := httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: cookie})
	rec := httptest.NewRecorder()
	h.handleBootstrap(rec, req)
	got := sessionCookie(t, rec)
	if got.Value != cookie || got.MaxAge != int(deviceSession.length.Seconds()) {
		t.Errorf("cookie = %+v, want the same one for another %v", got, deviceSession.length)
	}
	session, _ := h.sessions.Session(t.Context(), cookie)
	if left := time.Until(session.ExpiresAt); left < 89*24*time.Hour {
		t.Errorf("session ends in %v, want it renewed", left)
	}
}

func TestDeviceName(t *testing.T) {
	tests := []struct{ userAgent, want string }{
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Mobile/15E148 Safari/604.1", "Safari · iPhone"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148", "iPhone"},
		{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/160.0.0.0 Mobile Safari/537.36", "Chrome · Android"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/160.0.0.0 Safari/537.36 Edg/160.0.0.0", "Edge · Windows"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", "Firefox · Linux"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.1 Safari/605.1.15", "Safari · Mac"},
		{"curl/8.5.0", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			if got := deviceName(tt.userAgent); got != tt.want {
				t.Errorf("deviceName(%q) = %q, want %q", tt.userAgent, got, tt.want)
			}
		})
	}
}

func TestDevicesAddIssuesACodeThatSignsAnotherDeviceIn(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	h.otp = otp.New()
	phone := startSession(t, h.sessions, 42)
	if _, view := devicesRequest(t, h, phone, nil); !view.CanAdd || view.NewCode != "" {
		t.Fatalf("devices = %+v, want adding offered and no code yet", view)
	}
	status, view := devicesRequest(t, h, phone, url.Values{"action": {"add"}})
	if status != http.StatusOK || view.NewCode == "" {
		t.Fatalf("add = %d %+v, want a code", status, view)
	}
	rec := postCode(h, view.NewCode)
	if rec.Code != http.StatusOK {
		t.Fatalf("signing in with the code = %d: %s", rec.Code, rec.Body.String())
	}
	if id, ok := h.sessions.Get(t.Context(), sessionCookie(t, rec).Value); !ok || id != 42 {
		t.Errorf("new device is signed in to %d (%v), want 42", id, ok)
	}
}

func TestDevicesAddIsRefused(t *testing.T) {
	tests := []struct {
		name   string
		userID int64
		codes  *otp.Store
	}{
		{"to guests", -5, otp.New()},
		{"while codes are off", 42, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			h.otp = tt.codes
			cookie := startSession(t, h.sessions, tt.userID)
			if _, view := devicesRequest(t, h, cookie, nil); view.CanAdd {
				t.Error("adding a device is offered")
			}
			if status, view := devicesRequest(t, h, cookie, url.Values{"action": {"add"}}); status != http.StatusForbidden || view.NewCode != "" {
				t.Errorf("add = %d %+v, want 403", status, view)
			}
		})
	}
}

func postCode(h *Handler, code string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"code": code})
	req := httptest.NewRequest(http.MethodPost, "/ui/api/auth/otp", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.handleOTP(rec, req)
	return rec
}

func TestSignInCodeTriesAreLimited(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	h.otp = otp.New()
	for range codeTriesPerWindow {
		if rec := postCode(h, "0000-0000"); rec.Code != http.StatusForbidden {
			t.Fatalf("wrong code = %d, want 403", rec.Code)
		}
	}
	if rec := postCode(h, "0000-0000"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("try over the limit = %d, want 429", rec.Code)
	}
}
