package webapp

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// markUnmark is the form value that clears a word's mark; the others ride
// domain's own constants.
const (
	markUnmark    = "unmark"
	markForgotten = "forgotten"
)

// handleBrowseItemMark updates a word mark or resets its memory state.
func (h *Handler) handleBrowseItemMark(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}

	key := r.PostFormValue("key")
	view, found := h.loadBrowseItemView(r, userID, key)
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}

	ctx := r.Context()
	switch mark := r.PostFormValue("mark"); mark {
	case markUnmark:
		if err := h.scheduler.Unmark(ctx, userID, key); err != nil {
			slog.ErrorContext(ctx, "failed to unmark word", "error", err, "item_key", key)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
	case domain.MarkKnown, domain.MarkWeak, domain.MarkNext:
		if view.Mark != mark {
			if err := h.scheduler.Mark(ctx, userID, key, mark); err != nil {
				slog.ErrorContext(ctx, "failed to mark word", "error", err, "item_key", key)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
		}
	case markForgotten:
		current, err := h.scheduler.ItemProgress(ctx, userID, domain.ItemVocab, key)
		if err != nil {
			slog.ErrorContext(ctx, "failed to load progress for reset", "error", err, "item_key", key)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		resets := domain.WeakResets(current, userID, key, time.Now())
		if err := h.scheduler.ApplyMarkWithResets(ctx, userID, key, domain.MarkWeak, resets); err != nil {
			slog.ErrorContext(ctx, "failed to reset word", "error", err, "item_key", key)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
	default:
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}

	// Re-load so the rendered badge and buttons show the state that actually
	// persisted, not the state we hoped for. If the word vanished between the
	// writes and the re-read (deleted elsewhere), answer 404 rather than
	// rendering a ghost view.
	view, found = h.loadBrowseItemView(r, userID, key)
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}
	if err := h.render(w, r, "browse_item", view); err != nil {
		slog.ErrorContext(ctx, "failed to render browse item after mark", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
