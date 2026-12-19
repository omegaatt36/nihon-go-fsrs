package webapp

import (
	"log/slog"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type paramsView struct {
	Kind  domain.ItemKind
	Title string
}

// An unknown kind falls back to kana; only a stale or hand-typed URL reaches that path.
func (h *Handler) handleParams(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	d, ok := drills[domain.ItemKind(r.URL.Query().Get("kind"))]
	if !ok {
		d = kanaDrill
	}
	if d.enabled(h, w, r) {
		h.renderParams(w, r, d.kind)
	}
}

func (h *Handler) renderParams(w http.ResponseWriter, r *http.Request, kind domain.ItemKind) {
	if err := h.render(w, r, "params", paramsView{Kind: kind, Title: kindTitle(kind)}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render params", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Preferences live in browser localStorage rather than server state.
func (h *Handler) handlePreferences(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	if err := h.render(w, r, "preferences", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render preferences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
