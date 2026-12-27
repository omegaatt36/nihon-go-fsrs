package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const moreNewItems = 5

type planUnavailableView struct {
	More   int
	Paused bool
}

func (h *Handler) handleDailyPlanSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	_, available, err := h.scheduler.DailyPlan(r.Context(), userID, time.Now())
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to load daily plan", "error", err)
	}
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
		slog.ErrorContext(r.Context(), "failed to save daily plan", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to save daily plan")
		return
	}
	h.handleHome(w, r)
}

func (h *Handler) handleDailyPlanMore(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := h.scheduler.AllowMoreToday(r.Context(), userID, moreNewItems, time.Now()); err != nil {
		slog.ErrorContext(r.Context(), "failed to allow more new items today", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to save daily plan")
		return
	}
	h.handleHome(w, r)
}

func homeMoreNewItems(plan study.DailyPlan, available bool) int {
	if !available || !plan.Spent() || plan.LimitToday() == 0 {
		return 0
	}
	return moreNewItems
}

func (h *Handler) renderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request)) {
	plan, ok, err := h.scheduler.DailyPlan(r.Context(), userID, now)
	if err != nil {
		h.renderProgressUnavailable(w, r, "failed to load daily plan", err)
		return
	}
	if ok && plan.Spent() {
		h.renderPlanSpent(w, r, plan)
		return
	}
	empty(w, r)
}

func (h *Handler) renderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error) {
	slog.ErrorContext(r.Context(), msg, "error", err)
	renderError(w, r, http.StatusServiceUnavailable, msg)
}

func (h *Handler) renderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64) {
	h.renderNothingToAsk(w, r, userID, time.Now(), func(w http.ResponseWriter, r *http.Request) {
		h.renderPlanView(w, r, planUnavailableView{})
	})
}

func (h *Handler) renderPlanSpent(w http.ResponseWriter, r *http.Request, plan study.DailyPlan) {
	h.renderPlanView(w, r, planUnavailableView{More: moreNewItems, Paused: plan.NewLimit == 0})
}

func (h *Handler) renderPlanView(w http.ResponseWriter, r *http.Request, view planUnavailableView) {
	if err := h.render(w, r, "plan_unavailable", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render plan-unavailable", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
