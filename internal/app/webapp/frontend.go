package webapp

import (
	"log/slog"
	"net/http"
	"strings"
)

func (h *Handler) serveFrontend(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ui/", "/ui/home", "/ui/params", "/ui/preferences", "/ui/exam-plan", "/ui/grammar", "/ui/reminder", "/ui/quiz", "/ui/stats", "/ui/browse", "/ui/browse/item", "/ui/review", "/ui/summary", "/ui/reading", "/ui/courses", "/ui/course", "/ui/agents", "/ui/devices", "/ui/about":
	case "/ui/mock":
		if h.mockExams == nil {
			http.NotFound(w, r)
			return
		}
	case "/ui/admin":
		if h.adminID == 0 {
			http.NotFound(w, r)
			return
		}
	case "/ui/live", "/ui/role-play":
		if !h.ai.Enabled() {
			http.NotFound(w, r)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}
	entry, err := content.ReadFile("frontend/index.html")
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to read the frontend's entry page", "error", err)
		renderError(w, r, http.StatusInternalServerError, "frontend assets not built")
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(entry)
}

func serveFrontendAssets(mux router) {
	for _, pattern := range []string{"GET /ui/_app/", "GET /ui/icons/", "GET /ui/manifest.webmanifest", "GET /ui/service-worker.js"} {
		mux.HandleFunc(pattern, serveFrontendAsset)
	}
}

func serveFrontendAsset(w http.ResponseWriter, r *http.Request) {
	name := "frontend/" + strings.TrimPrefix(r.URL.Path, "/ui/")
	asset, err := content.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer asset.Close()
	info, err := asset.Stat()
	if err != nil || info.IsDir() {
		http.NotFound(w, r)
		return
	}
	data, err := content.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if strings.Contains(r.URL.Path, "/immutable/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	// Go knows this type only where the host's MIME table does, and the
	// container image has none.
	if strings.HasSuffix(name, ".webmanifest") {
		w.Header().Set("Content-Type", "application/manifest+json")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), strings.NewReader(string(data)))
}
