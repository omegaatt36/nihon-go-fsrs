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

// audioHandler serves /ui/static/audio/ from a directory on disk instead of
// the embedded FS, keeping clip bytes out of the binary. URLs are unchanged:
// the frontend still requests /ui/static/audio/... relative paths.
type audioHandler struct {
	// root is nil when no usable directory is configured; every request then
	// 404s with a single log line for the whole server, not per path.
	root fs.FS
	// private marks clips as per-user so shared caches such as a CDN or an
	// ingress cache do not hand them to visitors who are not signed in.
	private bool

	mu     sync.Mutex
	logged map[[sha256.Size]byte]bool
}

const audioURLPrefix = "/ui/static/audio/"

// Missing paths are attacker-controlled; cap both retained state and log volume.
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

// newPrivateAudioHandler is newAudioHandler with the clips cached per user
// when private is true.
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
	// The container image has no MIME table, and browsers told not to sniff
	// need the type spelled out.
	w.Header().Set("Content-Type", "audio/mpeg")
	http.StripPrefix(audioURLPrefix, http.FileServerFS(h.root)).ServeHTTP(w, r)
}

// logOnce suppresses repeats and stops logging after the process-wide handler
// budget is exhausted. Hashing also bounds storage for unusually long paths.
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
