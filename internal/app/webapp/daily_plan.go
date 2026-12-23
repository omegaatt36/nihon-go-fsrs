package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// moreNewItems is what one press of "learn more today" adds: a new account's
// whole day, small enough that the reviews it brings back stay manageable.
const moreNewItems = 5

// planUnavailableView says why a drill has nothing to ask. More is how many
// new items the learner may add for today, or 0 when that would not help.
type planUnavailableView struct {
	More int
	// Paused is true when the learner's own daily limit is 0, so tomorrow opens
	// no new items either.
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

// handleDailyPlanMore opens more new items for today only; the saved limit
// counts again tomorrow.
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

// homeMoreNewItems is how many new items the home page offers to add for today.
// It offers none to a learner who turned new items off, unless they already
// added some today.
func homeMoreNewItems(plan study.DailyPlan, available bool) int {
	if !available || !plan.Spent() || plan.LimitToday() == 0 {
		return 0
	}
	return moreNewItems
}

// renderNothingToAsk explains why a drill had nothing eligible: today's
// new-item slots are used up, or else empty, the drill's own reason.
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

// renderProgressUnavailable logs what failed and answers with an error, so a
// failed read never looks like a drill with nothing left to ask.
func (h *Handler) renderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error) {
	slog.ErrorContext(r.Context(), msg, "error", err)
	renderError(w, r, http.StatusServiceUnavailable, msg)
}

// renderPlanUnavailable shows a drill with nothing eligible: nothing in it is due
// or was seen before, and the daily plan has no new-item slot left today.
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
