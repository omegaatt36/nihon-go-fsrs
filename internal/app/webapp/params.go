package webapp

import (
	"log/slog"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

type paramsView struct {
	Kind  study.ItemKind
	Title string
}

// An unknown kind falls back to kana; only a stale or hand-typed URL reaches that path.
func (h *Handler) handleParams(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	d, ok := h.drillFor(r.URL.Query().Get("kind"))
	if !ok {
		d = h.defaultDrill()
	}
	if d.Enabled(w, r) {
		h.renderParams(w, r, d)
	}
}

func (h *Handler) renderParams(w http.ResponseWriter, r *http.Request, d webpart.Drill) {
	if err := h.render(w, r, "params", paramsView{Kind: d.Kind, Title: d.Title}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render params", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// Preferences live in browser localStorage rather than server state.
// preferencesView lists the drills this server offers, the ones whose
// progress the page can reset.
type preferencesView struct {
	Drills []study.ItemKind
}

func (h *Handler) handlePreferences(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.requireAuth(w, r); !ok {
		return
	}

	if err := h.render(w, r, "preferences", preferencesView{Drills: h.drillKinds}); err != nil {
		slog.ErrorContext(r.Context(), "failed to render preferences", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
