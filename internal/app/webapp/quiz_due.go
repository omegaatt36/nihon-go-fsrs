package webapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// dueNextHref carries no per-question state; NextDue re-evaluates what is overdue at
// request time. A queue question must return this href or the run becomes single-drill,
// and it must repeat the learner's "only" filter or the next question ignores it.
func dueNextHref(only ...study.ItemKind) string {
	params := url.Values{"kind": {"due"}}
	for _, kind := range only {
		params.Add("only", string(kind))
	}
	return "/ui/quiz?" + params.Encode()
}

// parseOnly reads the "only" drill filter; ok is false when a value names no drill.
func (h *Handler) parseOnly(values []string) (kinds []study.ItemKind, ok bool) {
	for _, value := range values {
		kind, valid := h.parseKind(value)
		if !valid {
			return nil, false
		}
		kinds = append(kinds, kind)
	}
	return kinds, true
}

// handleDueQuiz serves one mixed-queue question through the drill NextDue picks, reusing
// that drill's own generate-and-render path. Each branch ignores set and links back here.
func (h *Handler) handleDueQuiz(w http.ResponseWriter, r *http.Request, userID int64) {
	values := r.URL.Query()["skip"]
	if len(values) > 100 {
		renderError(w, r, http.StatusBadRequest, "too many skipped items")
		return
	}
	excluded := make([]practice.DueItem, 0, len(values))
	for _, value := range values {
		var parts []string
		if err := json.Unmarshal([]byte(value), &parts); err != nil || len(parts) != 3 {
			renderError(w, r, http.StatusBadRequest, "invalid skipped item")
			return
		}
		excluded = append(excluded, practice.DueItem{Kind: study.ItemKind(parts[0]), Direction: parts[1], ItemKey: parts[2]})
	}
	// "only" restricts the queue to the drills the learner chose to review; absent means all.
	only, ok := h.parseOnly(r.URL.Query()["only"])
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown drill")
		return
	}
	resolves := h.itemResolver(r.Context(), userID, only)
	due, ok, err := h.scheduler.NextDueWhere(r.Context(), userID, time.Now(), resolves, excluded...)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load review queue", "error", err)
		renderError(w, r, http.StatusServiceUnavailable, "failed to load review queue")
		return
	}
	if !ok {
		h.renderDueUnavailable(w, r)
		return
	}

	h.renderItemQuestion(w, r, userID, due, dueNextHref(only...), true)
}

// itemResolver reports whether an item can be asked now, from the drills in
// only when it names any. Course grammar and word-order sentences live in the
// learner's own rows, so they resolve per request, and textbook words the word
// list lacks are the learner's own vocabulary items.
func (h *Handler) itemResolver(ctx context.Context, userID int64, only []study.ItemKind) func(practice.DueItem) bool {
	askable := map[study.ItemKind]func(practice.DueItem) bool{}
	return func(d practice.DueItem) bool {
		if len(only) > 0 && !slices.Contains(only, d.Kind) {
			return false
		}
		registered, ok := h.drill(d.Kind)
		if !ok {
			return false
		}
		asks, loaded := askable[d.Kind]
		if !loaded {
			asks = registered.askable(h, ctx, userID)
			askable[d.Kind] = asks
		}
		return asks(d)
	}
}

// renderItemQuestion asks the one item due names through its drill's own
// question view, linking on to nextHref. queue marks a review-queue question,
// whose answer goes back to the queue; an item that cannot be asked renders
// the queue's "nothing due" state.
func (h *Handler) renderItemQuestion(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	d, ok := h.drill(due.Kind)
	if !ok {
		// NextDue only returns kinds RecordAnswer wrote, so this is unreachable today.
		// Degrading to "nothing due" is safer than a 500 if a future kind is not registered.
		slog.ErrorContext(r.Context(), "NextDue returned an unrecognized item kind", "kind", due.Kind)
		h.renderDueUnavailable(w, r)
		return
	}
	d.ask(h, w, r, userID, due, nextHref, queue)
}

func (h *Handler) renderDueUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := h.render(w, r, "due_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due-unavailable", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
