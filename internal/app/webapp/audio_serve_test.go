package webapp

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func newAudioTestHandler(t *testing.T, dir string) *audioHandler {
	t.Helper()
	return newAudioHandler(dir)
}

func captureLogs(t *testing.T, fn func()) int {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)
	fn()
	return strings.Count(buf.String(), "\n")
}

func TestAudioHandlerServesFromDisk(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "abc.mp3"), []byte("clip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "kana"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "kana", "a.mp3"), []byte("kana"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newAudioTestHandler(t, dir)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/abc.mp3", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "clip" {
		t.Fatalf("flat clip: got %d %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("cache-control = %q", cc)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/kana/a.mp3", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "kana" {
		t.Fatalf("kana clip: got %d %q", rec.Code, rec.Body.String())
	}
}

func TestAudioHandlerMissingFile404AndLogOnce(t *testing.T) {
	dir := t.TempDir()
	h := newAudioTestHandler(t, dir)

	req := func() *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/missing.mp3", nil))
		return rec
	}

	logs := captureLogs(t, func() {
		if rec := req(); rec.Code != http.StatusNotFound {
			t.Errorf("first miss: got %d", rec.Code)
		} else if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
			t.Errorf("404 response carried immutable cache-control = %q", cc)
		}
		if rec := req(); rec.Code != http.StatusNotFound {
			t.Errorf("second miss: got %d", rec.Code)
		}
	})
	if logs != 1 {
		t.Errorf("expected exactly 1 log for repeated missing path, got %d", logs)
	}
}

func TestAudioHandlerUnconfiguredDir404AndLogOnceOverall(t *testing.T) {
	h := newAudioTestHandler(t, "")

	request := func() {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/x.mp3", nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("unconfigured: got %d", rec.Code)
		}
		if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "immutable") {
			t.Errorf("unconfigured 404 response carried immutable cache-control = %q", cc)
		}
	}
	logs := captureLogs(t, func() {
		request()
		request()
		request()
	})
	if logs != 1 {
		t.Errorf("expected exactly 1 log for unconfigured dir across requests, got %d", logs)
	}
}

func TestAudioHandlerNonexistentDir404Once(t *testing.T) {
	h := newAudioTestHandler(t, filepath.Join(t.TempDir(), "nope"))
	logs := captureLogs(t, func() {
		for range 2 {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/x.mp3", nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("nonexistent dir: got %d", rec.Code)
			}
		}
	})
	if logs != 1 {
		t.Errorf("expected exactly 1 log at startup-equivalent check, got %d", logs)
	}
}

func TestAudioHandlerTraversalAttemptDoesNotEscape(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "secret.json"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newAudioTestHandler(t, dir)

	for _, p := range []string{"/ui/static/audio/../secret.json", "/ui/static/audio/%2e%2e/secret.json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		if rec.Code != http.StatusNotFound && rec.Code != http.StatusOK {
			t.Errorf("%s: unexpected status %d", p, rec.Code)
		}
		if rec.Body.String() == "secret" {
			t.Errorf("%s: escaped audio root", p)
		}
	}
}

func TestAudioHandlerConcurrentMissingLogsOnce(t *testing.T) {
	h := newAudioTestHandler(t, t.TempDir())

	logs := captureLogs(t, func() {
		var wg sync.WaitGroup
		for range 20 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/gone.mp3", nil))
				if rec.Code != http.StatusNotFound {
					t.Errorf("concurrent miss: got %d", rec.Code)
				}
			}()
		}
		wg.Wait()
	})
	if logs != 1 {
		t.Errorf("expected exactly 1 log for concurrent misses, got %d", logs)
	}
}

func TestAudioHandlerRejectsJSONAndServesVersionedMP3(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"audio-manifest.json", "build-cache.json", "index.json"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(dir, "words"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "words", "clip.mp3"), []byte("mp3bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := newAudioTestHandler(t, dir)

	for _, name := range []string{"audio-manifest.json", "build-cache.json", "index.json"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/"+name, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: got %d, want 404", name, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/static/audio/words/clip.mp3?v=1a2b3c4d", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "mp3bytes" {
		t.Fatalf("versioned mp3: got %d %q", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=31536000, immutable" {
		t.Errorf("cache-control = %q", cc)
	}
}
