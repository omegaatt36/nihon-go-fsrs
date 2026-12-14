package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// Non-dev mode so requireAuth's real cookie arm runs instead of the dev
// always-admit shortcut.
func newGuestTestHandler(t *testing.T, guestEnabled bool) *Handler {
	t.Helper()
	quiz := practice.NewQuiz(domain.All)
	allowlist := NewAllowlist("")
	if !guestEnabled {
		allowlist = NewAllowlist("111")
	}
	h, err := newHandler(Params{Quiz: quiz, Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo(), sessionMaxAge)})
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

func seedGuestSession(t *testing.T, h *Handler, userID int64) string {
	t.Helper()
	sid, err := h.sessions.NewID()
	if err != nil {
		t.Fatalf("sessions.NewID: %v", err)
	}
	putSession(t, h.sessions, sid, userID)
	return sid
}

// A negative guest userID must pass without any allowlist entry once the flag
// is set. Non-dev mode keeps the dev always-admit arm out of the way.
func TestRequireAuthAdmitsNegativeUserIDSessionWhenGuestAllowed(t *testing.T) {
	h := newGuestTestHandler(t, true)

	const guestUserID int64 = -12345
	sid := seedGuestSession(t, h, guestUserID)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/quiz?mode=hiragana&direction=forward&set=seion", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})

	h.handleQuiz(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleQuiz status = %d, want 200 (guest should be admitted when allowGuest is set)", rec.Code)
	}
}

// The same negative-id cookie must be rejected once the flag is off.
func TestRequireAuthRejectsNegativeUserIDSessionWhenGuestDisabled(t *testing.T) {
	h := newGuestTestHandler(t, false)

	const guestUserID int64 = -12345
	sid := seedGuestSession(t, h, guestUserID)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ui/quiz?mode=hiragana&direction=forward&set=seion", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})

	h.handleQuiz(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("handleQuiz status = %d, want 403 (guest flag unset must behave exactly as today)", rec.Code)
	}
}
