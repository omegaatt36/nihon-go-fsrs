package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func (h *Handler) handleDailyPlanSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	_, available, err := h.scheduler.DailyPlan(r.Context(), userID, time.Now())
	if err != nil || !available {
		renderError(w, r, http.StatusServiceUnavailable, "daily plan unavailable")
		return
	}
	limit, e1 := strconv.Atoi(r.PostFormValue("new_limit"))
	timezone := r.PostFormValue("timezone")
	if _, err := domain.ParseTimezone(timezone); err != nil || e1 != nil || limit < 0 || limit > 100 {
		renderError(w, r, http.StatusBadRequest, "invalid daily plan")
		return
	}
	if err := h.scheduler.SaveDailyPlan(r.Context(), userID, study.DailyPlan{NewLimit: limit, Timezone: timezone}); err != nil {
		renderError(w, r, http.StatusInternalServerError, "failed to save daily plan")
		return
	}
	h.handleHome(w, r)
}

// planSpent reports whether today's new-item slots are used up.
func (h *Handler) planSpent(r *http.Request, userID int64, now time.Time) bool {
	plan, ok, err := h.scheduler.DailyPlan(r.Context(), userID, now)
	return ok && err == nil && plan.Introduced >= plan.NewLimit
}

// renderPlanUnavailable shows a drill with nothing eligible: nothing in it is due
// or was seen before, and the daily plan has no new-item slot left today.
func (h *Handler) renderPlanUnavailable(w http.ResponseWriter, r *http.Request) {
	if err := h.render(w, r, "plan_unavailable", nil); err != nil {
		slog.ErrorContext(r.Context(), "failed to render plan-unavailable", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
