package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestFrontendNavigationAndRouteIsolation(t *testing.T) {
	h := newGuestEntryHandler(t, false)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, path := range []string{"/ui/", "/ui/home", "/ui/params?kind=kana", "/ui/browse/item?key=test", "/ui/reading?source=n5&id=test", "/ui/courses", "/ui/course?id=1", "/ui/grammar", "/ui/agents", "/ui/devices", "/ui/about"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/ui/_app/") {
				t.Fatalf("page status=%d; expected SvelteKit entry: %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "htmx") {
				t.Error("frontend entry loads legacy htmx")
			}
		})
	}
	for _, path := range []string{"/ui/mock?set=n5", "/ui/missing", "/ui/api/missing", "/ui/_app/missing.js", "/ui/static/missing.css"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status=%d, want 404", rec.Code)
			}
			if strings.Contains(rec.Body.String(), "/ui/_app/") {
				t.Error("missing resource received SPA shell")
			}
		})
	}
	t.Run("/ui/static/audio/missing.mp3", func(t *testing.T) {
		// The allowlist is set, so audio needs a session before a missing
		// clip can 404.
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/missing.mp3", nil))
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "/ui/_app/") {
			t.Fatalf("without a session: status=%d, want 401 without the SPA shell", rec.Code)
		}
		putSession(t, h.sessions, "member", 111)
		req := httptest.NewRequest(http.MethodGet, "/ui/static/audio/missing.mp3", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "member"})
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "/ui/_app/") {
			t.Fatalf("signed in: status=%d, want 404 without the SPA shell", rec.Code)
		}
	})
	t.Run("mock SPA route enabled when mockExams configured", func(t *testing.T) {
		mockHandler := newTestHandler(t)
		mockMux := http.NewServeMux()
		mockHandler.registerRoutes(mockMux)
		rec := httptest.NewRecorder()
		mockMux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/mock?set=n5", nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "/ui/_app/") {
			t.Fatalf("mock status=%d; expected SvelteKit entry: %s", rec.Code, rec.Body.String())
		}
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/health", nil))
	if rec.Code != 200 || rec.Body.String() != "ok" {
		t.Fatalf("health = %d %s", rec.Code, rec.Body.String())
	}
}

func newGuestEntryHandler(t *testing.T, guestEnabled bool) *Handler {
	t.Helper()
	quiz := practice.NewQuiz(domain.All)
	allowlist := NewAllowlist("")
	if !guestEnabled {
		allowlist = NewAllowlist("111")
	}
	h, err := newHandler(Params{Quizzes: practice.Quizzes{Kana: quiz}, Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo())})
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
