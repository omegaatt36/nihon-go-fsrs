package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
)

type learningDay struct {
	Drills          int
	SecondsPerDrill int
	Shadowed        int
	ShadowDue       int
	webpart.ShadowRound
	Mission string
	Spoke   bool

	now           time.Time
	newLeft       int
	newWords      map[string]struct{}
	answeredWords map[string]float64
	answered      map[study.ItemKind]map[string]bool
	rolePlayLines int
}

func (h *Handler) learningDay(r *http.Request, userID int64, plan study.DailyPlan, now time.Time) *learningDay {
	ctx := r.Context()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	answers, err := h.scheduler.AnswersSince(ctx, userID, start)
	if err != nil {
		slog.WarnContext(ctx, "failed to load today's answers", "error", err)
		return nil
	}
	newWords, err := h.scheduler.IntroducedToday(ctx, userID, h.words.Kind, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load today's new words", "error", err)
		return nil
	}
	answeredWords, err := h.scheduler.RetrievabilityFor(ctx, userID, h.words.Kind, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to load answered words", "error", err)
		return nil
	}
	day := &learningDay{now: now, newLeft: max(plan.LimitToday()-plan.Introduced, 0), newWords: newWords, answeredWords: answeredWords, SecondsPerDrill: drillPace(answers), answered: map[study.ItemKind]map[string]bool{}}
	done := map[string]bool{}
	for _, answer := range answers {
		if day.answered[answer.ItemKind] == nil {
			day.answered[answer.ItemKind] = map[string]bool{}
		}
		day.answered[answer.ItemKind][answer.ItemKey] = true
		if answer.ItemKind == drill.KindShadow {
			done[answer.ItemKey] = true
		} else if answer.InputMode != study.InputSpoken {
			day.Drills++
		}
	}
	day.Shadowed = len(done)
	if h.shadowing != nil {
		day.ShadowRound = h.shadowing(ctx, userID, now, done)
	}
	if h.aiAvailable(ctx, userID, ai.Live) && h.missions != nil {
		spoke, err := h.missions.PracticedMission(ctx, userID, start)
		if err != nil {
			slog.WarnContext(ctx, "failed to load speaking mission history", "error", err)
		} else if plans := h.liveMissions(ctx, userID, now); len(plans) > 0 {
			day.Mission = plans[0].ID
			day.Spoke = spoke
		}
	}
	if h.aiAvailable(ctx, userID, ai.RolePlay) {
		lines, err := h.ai.Uses(ctx, ai.Call{UserID: userID, Now: now}, ai.RolePlay)
		if err != nil {
			slog.WarnContext(ctx, "failed to load today's role-play use", "error", err)
		}
		day.rolePlayLines = lines
	}
	return day
}

// MissionHistory tells whether the learner has spoken in a Live mission.
type MissionHistory interface {
	PracticedMission(ctx context.Context, userID int64, since time.Time) (bool, error)
}

func drillPace(answers []study.AnswerRecord) int {
	var gaps []int
	var previous time.Time
	for _, answer := range answers {
		if answer.ItemKind == drill.KindShadow || answer.InputMode == study.InputSpoken {
			previous = time.Time{}
			continue
		}
		gap := answer.AnsweredAt.Sub(previous)
		if !previous.IsZero() && gap >= time.Second && gap <= time.Minute {
			gaps = append(gaps, int(gap.Round(time.Second)/time.Second))
		}
		previous = answer.AnsweredAt
	}
	if len(gaps) < 4 {
		return 0
	}
	slices.Sort(gaps)
	return (gaps[(len(gaps)-1)/2] + gaps[len(gaps)/2] + 1) / 2
}
