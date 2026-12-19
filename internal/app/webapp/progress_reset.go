package webapp

import (
	"log/slog"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// parseKind accepts only a known drill kind, so a hand-typed value can never reach a delete.
func parseKind(raw string) (study.ItemKind, bool) {
	for _, kind := range domain.ItemKinds {
		if string(kind) == raw {
			return kind, true
		}
	}
	return "", false
}

// handleProgressReset erases one drill's learning records for the signed-in learner.
func (h *Handler) handleProgressReset(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	kind, ok := parseKind(r.PostFormValue("kind"))
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown drill")
		return
	}
	if err := h.scheduler.ResetKind(r.Context(), userID, kind); err != nil {
		slog.ErrorContext(r.Context(), "failed to reset drill progress", "error", err, "kind", kind)
		renderError(w, r, http.StatusInternalServerError, "failed to reset progress")
		return
	}
	h.handleHome(w, r)
}
