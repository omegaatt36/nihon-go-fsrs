package webapp

import (
	"crypto/sha256"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"strings"
	"sync"
)

type audioHandler struct {
	root fs.FS
	// why: per-user clips must be marked private so shared caches (CDN/ingress) cannot serve them to signed-out visitors
	private bool

	mu     sync.Mutex
	logged map[[sha256.Size]byte]bool
}

const audioURLPrefix = "/ui/static/audio/"

const audioLogLimit = 256

func newAudioHandler(dir string) *audioHandler {
	h := &audioHandler{logged: map[[sha256.Size]byte]bool{}}
	if dir == "" {
		return h
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		h.logOnce("audio dir unusable", dir)
		return h
	}
	h.root = os.DirFS(dir)
	return h
}

func newPrivateAudioHandler(dir string, private bool) *audioHandler {
	h := newAudioHandler(dir)
	h.private = private
	return h
}

func (h *audioHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, ".mp3") {
		http.NotFound(w, r)
		return
	}
	if h.root == nil {
		h.logOnce("audio dir not configured", "NIHONGO_AUDIO_DIR")
		http.NotFound(w, r)
		return
	}

	name := path.Clean(strings.TrimPrefix(r.URL.Path, audioURLPrefix))
	if _, err := fs.Stat(h.root, name); err != nil {
		h.logOnce("audio file missing", r.URL.Path)
		http.NotFound(w, r)
		return
	}
	visibility := "public"
	if h.private {
		visibility = "private"
	}
	w.Header().Set("Cache-Control", visibility+", max-age=31536000, immutable")
	w.Header().Set("Content-Type", "audio/mpeg")
	http.StripPrefix(audioURLPrefix, http.FileServerFS(h.root)).ServeHTTP(w, r)
}

func (h *audioHandler) logOnce(msg, key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	digest := sha256.Sum256([]byte(msg + "\x00" + key))
	if h.logged[digest] || len(h.logged) >= audioLogLimit {
		return
	}
	h.logged[digest] = true
	slog.Error(msg, "key", key)
}
