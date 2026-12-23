package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// aiDailyLimit is the per-learner daily quota for feature; 0 turns it off.
func (h *Handler) aiDailyLimit(feature domain.AIFeature) int {
	if limit, ok := h.aiLimits[feature]; ok {
		return limit
	}
	return domain.DefaultAIDailyLimit(feature)
}

// aiAvailable reports whether userID may see and use feature at all; the
// daily quota is checked only when a call is made.
func (h *Handler) aiAvailable(ctx context.Context, userID int64, feature domain.AIFeature) bool {
	return h.live != nil && h.liveAllowed(ctx, userID) && h.aiDailyLimit(feature) > 0
}

// learnerNow is now in the learner's daily-plan zone, so "today" for a quota
// matches the day the home page counts answers for.
func (h *Handler) learnerNow(r *http.Request, userID int64, now time.Time) time.Time {
	return h.learnerLocalTime(r.Context(), userID, now)
}

// learnerLocalTime is now in the time zone of the learner's daily plan, or
// unchanged when they have none.
func (h *Handler) learnerLocalTime(ctx context.Context, userID int64, now time.Time) time.Time {
	plan, ok, err := h.scheduler.DailyPlan(ctx, userID, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load daily plan zone", "error", err)
	}
	if ok && err == nil {
		return inPlanZone(plan, now)
	}
	return now
}

// inPlanZone is now in plan's time zone, or unchanged when the zone does not
// resolve.
func inPlanZone(plan study.DailyPlan, now time.Time) time.Time {
	zone, err := domain.ParseTimezone(plan.Timezone)
	if err != nil {
		return now
	}
	return now.In(zone)
}

// reserveAIUse takes one call of feature from userID's quota for today. When
// the call may not go ahead it writes the error response and returns false;
// otherwise release returns the call if the upstream request then fails.
func (h *Handler) reserveAIUse(w http.ResponseWriter, r *http.Request, userID int64, feature domain.AIFeature) (release func(), ok bool) {
	limit := h.aiDailyLimit(feature)
	local := h.learnerNow(r, userID, time.Now())
	day := local.Format(time.DateOnly)
	reserved, err := h.aiUsage.ReserveAIUse(r.Context(), userID, feature, day, limit)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to reserve ai use", "error", err, "feature", feature)
		renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not check today's AI usage. Please try again later.", "暫時無法確認今天的 AI 用量，請稍後重試。"))
		return nil, false
	}
	if !reserved {
		midnight := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, local.Location())
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(time.Until(midnight).Seconds()))))
		renderUserError(w, r, http.StatusTooManyRequests, localeText(r,
			"Today's limit of "+strconv.Itoa(limit)+" uses for this AI feature is reached. It resets tomorrow.",
			"這項 AI 功能今天的 "+strconv.Itoa(limit)+" 次額度已用完，明天會重新計算。"))
		return nil, false
	}
	return func() {
		// The request's context may already be cancelled when the upstream call failed.
		if err := h.aiUsage.ReleaseAIUse(context.WithoutCancel(r.Context()), userID, feature, day); err != nil {
			slog.WarnContext(r.Context(), "failed to release ai use", "error", err, "feature", feature)
		}
	}, true
}
