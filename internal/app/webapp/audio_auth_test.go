package webapp

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func newAudioAuthHandler(t *testing.T, allowed string) *Handler {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "abc.mp3"), []byte("clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, err := newHandler(Params{
		Quizzes:   practice.Quizzes{Kana: practice.NewQuiz(domain.All)},
		Allowlist: NewAllowlist(allowed),
		Sessions:  NewSessionStore(newMemorySessionRepo()),
		AudioDir:  dir,
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { h.sessions.Close() })
	return h
}

func serveAudioClip(h *Handler, sid string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	req := httptest.NewRequest(http.MethodGet, "/ui/static/audio/abc.mp3", nil)
	if sid != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestAudioOpenWhenAllowlistEmpty(t *testing.T) {
	h := newAudioAuthHandler(t, "")
	rec := serveAudioClip(h, "")
	if rec.Code != http.StatusOK || rec.Body.String() != "clip" {
		t.Fatalf("open deployment without a session: got %d %q, want the clip", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("cache-control = %q, want public", cc)
	}
}

func TestAudioNeedsSignInWhenAllowlistSet(t *testing.T) {
	h := newAudioAuthHandler(t, "777")

	if rec := serveAudioClip(h, ""); rec.Code != http.StatusUnauthorized || rec.Body.String() == "clip" {
		t.Fatalf("no session: got %d, want 401 without the clip", rec.Code)
	}
	if rec := serveAudioClip(h, "unknown-session"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unknown session: got %d, want 401", rec.Code)
	}

	putSession(t, h.sessions, "outsider", 999)
	if rec := serveAudioClip(h, "outsider"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session of a user off the list: got %d, want 401", rec.Code)
	}
	putSession(t, h.sessions, "old-guest", -5)
	if rec := serveAudioClip(h, "old-guest"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("old guest session: got %d, want 401", rec.Code)
	}

	putSession(t, h.sessions, "member", 777)
	rec := serveAudioClip(h, "member")
	if rec.Code != http.StatusOK || rec.Body.String() != "clip" {
		t.Fatalf("allowed user: got %d %q, want the clip", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, max-age=31536000, immutable" {
		t.Errorf("cache-control = %q, want private so shared caches keep no copy", cc)
	}
}
