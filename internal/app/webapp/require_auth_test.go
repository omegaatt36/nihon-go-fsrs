package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func newGuestTestHandler(t *testing.T, guestEnabled bool) *Handler {
	t.Helper()
	quiz := practice.NewQuiz(domain.All)
	allowlist := NewAllowlist("")
	if !guestEnabled {
		allowlist = NewAllowlist("111")
	}
	h, err := newJapaneseHandler(practice.Quizzes{Kana: quiz}, Params{Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo())})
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
	sid := startSession(t, h.sessions, userID)
	return sid
}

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
