package webapp

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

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
	only, ok := h.parseOnly(r.URL.Query()["only"])
	if !ok {
		renderError(w, r, http.StatusBadRequest, "unknown drill")
		return
	}
	now, resolves := time.Now(), h.itemResolver(r.Context(), userID, only)
	due, ok, err := h.scheduler.NextDueWhere(r.Context(), userID, now, resolves, excluded...)
	if err == nil && !ok {
		due, ok, err = h.nextUntested(r.Context(), userID, now, only, excluded)
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load review queue", "error", err)
		renderError(w, r, http.StatusServiceUnavailable, "failed to load review queue")
		return
	}
	if !ok {
		h.renderDueUnavailable(w, r)
		return
	}

	h.renderItemQuestion(w, r, userID, due, webpart.DueNextHref(only...), true)
}

func (h *Handler) itemResolver(ctx context.Context, userID int64, only []study.ItemKind) webpart.AskableFunc {
	askable := map[study.ItemKind]webpart.AskableFunc{}
	return func(d practice.DueItem) (bool, error) {
		if len(only) > 0 && !slices.Contains(only, d.Kind) {
			return false, nil
		}
		registered, ok := h.drill(d.Kind)
		if !ok {
			return false, nil
		}
		asks, loaded := askable[d.Kind]
		if !loaded {
			asks = registered.Askable(ctx, userID)
			askable[d.Kind] = asks
		}
		return asks(d)
	}
}

func (h *Handler) countsAsDue(ctx context.Context, userID int64) webpart.AskableFunc {
	resolves := h.itemResolver(ctx, userID, nil)
	shadows := sync.OnceValue(func() map[string]course.Sentence { return sentencesByKey(h.shadowLessons(ctx, userID)) })
	return func(d practice.DueItem) (bool, error) {
		if d.Kind == drill.KindShadow {
			if !h.courseShadow {
				return true, nil
			}
			_, found := shadows()[d.ItemKey]
			return found, nil
		}
		return resolves(d)
	}
}

func (h *Handler) dueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error) {
	counts, err := h.scheduler.DueCounts(ctx, userID, now, h.countsAsDue(ctx, userID))
	if err != nil || counts == nil {
		return counts, err
	}
	untested, err := h.untestedItems(ctx, userID, now)
	if err != nil {
		return nil, err
	}
	for _, item := range untested.forToday() {
		counts[item.kind]++
	}
	return counts, nil
}

type reportSchedule struct {
	*practice.Scheduler
	h *Handler
}

func (s reportSchedule) MarksFor(ctx context.Context, userID int64) (map[string]string, error) {
	return s.Scheduler.MarksFor(ctx, userID), nil
}

func (s reportSchedule) DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, error) {
	plan, _, err := s.Scheduler.DailyPlan(ctx, userID, now)
	return plan, err
}

func (s reportSchedule) DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error) {
	return s.h.dueCounts(ctx, userID, now)
}

func (h *Handler) renderItemQuestion(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool) {
	d, ok := h.drill(due.Kind)
	if !ok {
		slog.ErrorContext(r.Context(), "NextDue returned an unrecognized item kind", "kind", due.Kind)
		h.renderDueUnavailable(w, r)
		return
	}
	d.Ask(w, r, userID, due, nextHref, queue)
}

func (h *Handler) renderDueUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := h.render(w, r, "due_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render due-unavailable", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
