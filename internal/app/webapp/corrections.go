package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// correctionView answers a save or a delete: ID is the saved correction's,
// 0 after a delete.
type correctionView struct {
	ID int64
}

// handleCorrectionSave keeps a role-play correction the learner chose to
// practise, so the sentence drill asks for it with their own line as a wrong
// option.
func (h *Handler) handleCorrectionSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	c := domain.Correction{
		Said:    strings.TrimSpace(r.PostFormValue("said")),
		JA:      strings.TrimSpace(r.PostFormValue("ja")),
		ZH:      strings.TrimSpace(r.PostFormValue("zh")),
		Note:    strings.TrimSpace(r.PostFormValue("note")),
		Created: time.Now(),
	}
	if !c.Valid() {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "This correction can't be saved.", "這句修正無法加入複習。"))
		return
	}
	saved, err := h.corrections.SaveCorrection(r.Context(), userID, c)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to save a correction", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if err := h.render(w, r, "correction", correctionView{ID: saved.ID}); err != nil {
		slog.WarnContext(r.Context(), "failed to render a saved correction", "error", err)
	}
}

// handleCorrectionDelete takes a saved correction back out of the drill. Its
// progress stays, so saving it again picks up where it left off.
func (h *Handler) handleCorrectionDelete(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(r.PostFormValue("id"), 10, 64)
	if err != nil {
		renderError(w, r, http.StatusBadRequest, "bad id")
		return
	}
	found, err := h.corrections.DeleteCorrection(r.Context(), userID, id)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to delete a correction", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}
	if err := h.render(w, r, "correction", correctionView{}); err != nil {
		slog.WarnContext(r.Context(), "failed to render a deleted correction", "error", err)
	}
}
