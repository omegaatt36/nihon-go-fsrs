package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func newAdminTestHandler(t *testing.T, adminID int64, allowlist *Allowlist, devMode bool) *Handler {
	t.Helper()
	if allowlist == nil {
		allowlist = NewAllowlist("777")
	}
	h, err := newJapaneseHandler(practice.Quizzes{Kana: practice.NewQuiz(domain.All)}, Params{
		Allowlist:   allowlist,
		AdminUserID: adminID,
		DevMode:     devMode,
		Sessions:    NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		h.sessions.Close()
	})
	return h
}

func adminRequestWithSession(t *testing.T, h *Handler, userID int64) (*httptest.ResponseRecorder, *http.Request) {
	t.Helper()
	sid := startSession(t, h.sessions, userID)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/admin/overview", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})
	return rec, req
}

func TestRequireAdminAdmitsMatchingSessionUserID(t *testing.T) {
	h := newAdminTestHandler(t, 777, nil, false)

	rec, req := adminRequestWithSession(t, h, 777)
	if _, ok := h.requireAdmin(rec, req); !ok {
		t.Fatal("requireAdmin(matching admin session) = false, want true")
	}
	if rec.Code == http.StatusForbidden {
		t.Fatalf("requireAdmin wrote status %d for the admin user", rec.Code)
	}
}

func TestRequireAdminRejectsNonMatchingUserID(t *testing.T) {
	h := newAdminTestHandler(t, 777, nil, false)

	rec, req := adminRequestWithSession(t, h, 111)
	if _, ok := h.requireAdmin(rec, req); ok {
		t.Fatal("requireAdmin(non-admin session) = true, want false")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("requireAdmin non-admin status = %d, want 403", rec.Code)
	}
}

func TestRequireAdminRejectsGuestAndNegativeUserIDs(t *testing.T) {
	h := newAdminTestHandler(t, 777, NewAllowlist(""), false)

	for _, userID := range []int64{-12345, -1} {
		rec, req := adminRequestWithSession(t, h, userID)
		if _, ok := h.requireAdmin(rec, req); ok {
			t.Errorf("requireAdmin(guest session %d) = true, want false", userID)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("requireAdmin guest %d status = %d, want 403", userID, rec.Code)
		}
	}
}

func TestRequireAdminRejectsMissingSession(t *testing.T) {
	h := newAdminTestHandler(t, 777, nil, false)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/admin/overview", nil)
	if _, ok := h.requireAdmin(rec, req); ok {
		t.Fatal("requireAdmin(no cookie) = true, want false")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("requireAdmin no-cookie status = %d, want 403", rec.Code)
	}
}

// Unrestricted mode never grants admin; only an exact positive-ID match does.
func TestRequireAdminUnrestrictedDoesNotGrantAnyone(t *testing.T) {
	h := newAdminTestHandler(t, 777, NewAllowlist(""), false)

	const someone int64 = 999
	sid := startSession(t, h.sessions, someone)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/admin/overview", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})

	if _, ok := h.requireAdmin(rec, req); ok {
		t.Fatal("requireAdmin(unrestricted non-admin) = true, want false")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

// Pin: an explicit admin ID match governs admission even in unrestricted
// mode; unrestricted mode only denies implicit grants.
func TestRequireAdminUnrestrictedStillAdmitsExactAdminMatch(t *testing.T) {
	h := newAdminTestHandler(t, 777, NewAllowlist(""), false)

	rec, req := adminRequestWithSession(t, h, 777)
	if _, ok := h.requireAdmin(rec, req); !ok {
		t.Fatal("requireAdmin(unrestricted exact admin match) = false, want true")
	}
	if rec.Code == http.StatusForbidden {
		t.Fatalf("requireAdmin wrote status %d for the admin user", rec.Code)
	}
}

func TestRequireAdminDisabledAlwaysDenies(t *testing.T) {
	h := newAdminTestHandler(t, 0, nil, false)

	rec, req := adminRequestWithSession(t, h, 777)
	if _, ok := h.requireAdmin(rec, req); ok {
		t.Fatal("requireAdmin(admin disabled) = true, want false")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestRequireAdminDevModeRequiresSession(t *testing.T) {
	h := newAdminTestHandler(t, 777, nil, true)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/admin/overview", nil)
	if _, ok := h.requireAdmin(rec, req); ok {
		t.Fatal("requireAdmin(dev mode) accepted unauthenticated request")
	}
}

func TestParseAdminUserID(t *testing.T) {
	cases := []struct {
		raw         string
		wantID      int64
		wantEnabled bool
	}{
		{"", 0, false},
		{"   ", 0, false},
		{"abc", 0, false},
		{"0", 0, false},
		{"-5", 0, false},
		{"123456", 123456, true},
		{" 999 ", 999, true},
	}
	for _, tc := range cases {
		id, enabled := ParseAdminUserID(tc.raw)
		if id != tc.wantID || enabled != tc.wantEnabled {
			t.Errorf("ParseAdminUserID(%q) = (%d, %v), want (%d, %v)", tc.raw, id, enabled, tc.wantID, tc.wantEnabled)
		}
	}
}

func TestNewHandlerDevModePlusAdminStoresConfig(t *testing.T) {
	// The warn itself is a log side effect; this test pins that construction
	// succeeds and the handler stores the combination correctly.
	h, err := newJapaneseHandler(practice.Quizzes{Kana: practice.NewQuiz(domain.All)}, Params{
		Allowlist:   NewAllowlist(""),
		AdminUserID: 42,
		DevMode:     true,
		Sessions:    NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	defer h.sessions.Close()

	if !h.devMode || h.adminID != 42 {
		t.Fatalf("handler devMode=%v adminID=%d, want true/42", h.devMode, h.adminID)
	}
}

// A signed credential only buys a session at sign-in. It must open nothing by
// itself, or every page would need its own copy of the sign-in checks.
func TestInitDataAloneOpensNothing(t *testing.T) {
	const botToken = "test-bot-token"
	h := newAdminTestHandler(t, 777, NewAllowlist(""), false)
	h.botToken = botToken

	initData := makeInitData(t, botToken, 777, "admin", time.Now())
	inHeader := httptest.NewRequest(http.MethodGet, "/ui/admin", nil)
	inHeader.Header.Set(initDataHeader, initData)
	inURL := httptest.NewRequest(http.MethodGet, "/ui/admin?init_data="+url.QueryEscape(initData), nil)
	for name, req := range map[string]*http.Request{"header": inHeader, "URL": inURL} {
		if _, ok := h.requireAdmin(httptest.NewRecorder(), req); ok {
			t.Errorf("requireAdmin accepted init_data from the %s", name)
		}
		if _, ok := h.requireAuth(httptest.NewRecorder(), req); ok {
			t.Errorf("requireAuth accepted init_data from the %s", name)
		}
	}
}
