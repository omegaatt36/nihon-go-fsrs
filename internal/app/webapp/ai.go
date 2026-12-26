package webapp

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
)

// aiAvailable reports whether userID may see and use feature at all; the
// daily quota is checked only when a call is made.
func (h *Handler) aiAvailable(ctx context.Context, userID int64, feature domain.AIFeature) bool {
	return h.ai.Offers(feature) && h.liveAllowed(ctx, userID)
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

// askText asks the model for a text answer, as ask does.
func (h *Handler) askText(w http.ResponseWriter, r *http.Request, userID int64, feature domain.AIFeature, prompt ai.Prompt) (answer string, ok bool) {
	ok = h.ask(w, r, userID, feature, prompt, func(text string) error {
		answer = text
		return nil
	})
	return answer, ok
}

// ask sends prompt to the model for a learner who may use feature, and hands
// the answer to read. When that fails it writes the error response and
// returns false.
func (h *Handler) ask(w http.ResponseWriter, r *http.Request, userID int64, feature domain.AIFeature, prompt ai.Prompt, read func(answer string) error) bool {
	if err := h.askAI(r.Context(), userID, feature, prompt, read); err != nil {
		h.renderAIError(w, r, feature, err)
		return false
	}
	return true
}

// askAI is ask for a caller that handles the failure itself.
func (h *Handler) askAI(ctx context.Context, userID int64, feature domain.AIFeature, prompt ai.Prompt, read func(answer string) error) error {
	call := ai.Call{UserID: userID, Now: h.learnerLocalTime(ctx, userID, time.Now())}
	return h.ai.Ask(ctx, call, feature, prompt, read)
}

// renderAIError answers a call that ai.Service refused or that failed.
func (h *Handler) renderAIError(w http.ResponseWriter, r *http.Request, feature domain.AIFeature, err error) {
	if limit, ok := errors.AsType[*ai.LimitError](err); ok {
		// Whole seconds, rounded up, so a retry never comes too early.
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(limit.RetryAfter.Seconds())))))
		if limit.Reason == ai.LiveBusy {
			renderError(w, r, http.StatusTooManyRequests, "live session limit reached; try again later")
			return
		}
		renderUserError(w, r, http.StatusTooManyRequests, aiLimitText(r, feature, limit))
		return
	}
	if errors.Is(err, ai.ErrUsageUnavailable) {
		slog.ErrorContext(r.Context(), "failed to reserve ai use", "error", err, "feature", feature)
		renderUserError(w, r, http.StatusServiceUnavailable, localeText(r, "Could not check today's AI usage. Please try again later.", "暫時無法確認今天的 AI 用量，請稍後重試。"))
		return
	}
	slog.WarnContext(r.Context(), "ai call failed", "error", err, "feature", feature)
	renderUserError(w, r, http.StatusBadGateway, aiFailureText(r, feature))
}

func aiLimitText(r *http.Request, feature domain.AIFeature, limit *ai.LimitError) string {
	scoring := feature == domain.AIPronounce
	switch {
	case limit.Reason == ai.Daily:
		return localeText(r,
			"Today's limit of "+strconv.Itoa(limit.Limit)+" uses for this AI feature is reached. It resets tomorrow.",
			"這項 AI 功能今天的 "+strconv.Itoa(limit.Limit)+" 次額度已用完，明天會重新計算。")
	case limit.Reason == ai.Hourly && feature == domain.AIReading:
		return localeText(r, "Hourly AI reading tutor limit reached. Please try again later.", "AI 陪讀已達每小時用量上限，請稍後再試。")
	case limit.Reason == ai.Hourly && scoring:
		return localeText(r, "Hourly pronunciation scoring limit reached. Please try again later.", "發音評分已達每小時用量上限，請稍後再試。")
	case limit.Reason == ai.Hourly:
		return localeText(r, "Hourly limit for this AI feature reached. Please try again later.", "這項 AI 功能已達每小時用量上限，請稍後再試。")
	case scoring:
		return localeText(r, "Scoring another recording right now. Please try again shortly.", "正在評分其他錄音，請稍後重試。")
	default:
		return localeText(r, "AI is answering another question right now. Please try again shortly.", "AI 正在回答其他問題，請稍後重試。")
	}
}

func aiFailureText(r *http.Request, feature domain.AIFeature) string {
	switch feature {
	case domain.AIExplain:
		return localeText(r, "AI could not explain this right now. Please try again later.", "AI 暫時無法解釋，請稍後重試。")
	case domain.AIMnemonic:
		return localeText(r, "AI could not write a memory aid right now. Please try again later.", "AI 暫時無法產生記憶法，請稍後重試。")
	case domain.AIRolePlay:
		return localeText(r, "AI could not reply right now. Please try again.", "AI 暫時無法回應，請再試一次。")
	case domain.AIStory:
		return localeText(r, "AI could not write a text right now. Please try again later.", "AI 暫時寫不出短文，請稍後重試。")
	case domain.AIPronounce:
		return localeText(r, "Could not score pronunciation right now. Please try again later.", "暫時無法評分，請稍後重試。")
	case ai.LiveReview:
		return localeText(r, "AI could not check this conversation right now. Please try again later.", "AI 暫時無法整理這段對話，請稍後重試。")
	default:
		return localeText(r, "AI could not answer right now. Please try again later.", "AI 暫時無法回答，請稍後重試。")
	}
}
