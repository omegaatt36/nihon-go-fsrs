package webapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
)

func (h *Handler) serveFrontend(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/ui/", "/ui/home", "/ui/params", "/ui/preferences", "/ui/reminder", "/ui/quiz", "/ui/stats", "/ui/review", "/ui/summary", "/ui/courses", "/ui/course", "/ui/agents", "/ui/devices", "/ui/about":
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
	case courseShadowHref:
		if !h.courseShadow {
			http.NotFound(w, r)
			return
		}
	case courseWordPath:
		if h.mnemonics == nil {
			http.NotFound(w, r)
			return
		}
	default:
		if !h.hasPage(strings.TrimPrefix(r.URL.Path, "/ui/")) {
			http.NotFound(w, r)
			return
		}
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
	for _, pattern := range []string{"GET /ui/_app/", "GET /ui/icons/", "GET /ui/service-worker.js"} {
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
	http.ServeContent(w, r, info.Name(), info.ModTime(), strings.NewReader(string(data)))
}

const defaultAppName = "nihon-go-fsrs"

func (h *Handler) serveManifest(w http.ResponseWriter, r *http.Request) {
	data, err := content.ReadFile("frontend/manifest.webmanifest")
	if err == nil && h.appName != defaultAppName {
		data, err = renamedManifest(data, h.appName)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to read the web app manifest", "error", err)
		renderError(w, r, http.StatusInternalServerError, "frontend assets not built")
		return
	}
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write(data)
}

func renamedManifest(data []byte, name string) ([]byte, error) {
	var manifest map[string]any
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	manifest["name"], manifest["short_name"] = name, name
	return json.Marshal(manifest)
}
