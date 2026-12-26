package webapp

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
)

type learningDay struct {
	Drills          int
	SecondsPerDrill int
	Shadowed        int
	// ShadowDue counts every due shadow card, matching the bot reminder, even
	// past the day's goal; TotalDue leaves these to the reader.
	ShadowDue int
	webpart.ShadowRound
	Mission string
	Spoke   bool

	// answered holds the item keys answered today by kind, and rolePlayLines
	// the role-play lines sent today, for a textbook lesson's path.
	answered      map[study.ItemKind]map[string]bool
	rolePlayLines int
}

// Count participation, not mastery. Repeating a recording does not fill the day.
func (h *Handler) learningDay(r *http.Request, userID int64, now time.Time) *learningDay {
	ctx := r.Context()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	answers, err := h.scheduler.AnswersSince(ctx, userID, start)
	if err != nil {
		slog.WarnContext(ctx, "failed to load today's answers", "error", err)
		return nil
	}
	day := &learningDay{SecondsPerDrill: drillPace(answers), answered: map[study.ItemKind]map[string]bool{}}
	done := map[string]bool{}
	for _, answer := range answers {
		if day.answered[answer.ItemKind] == nil {
			day.answered[answer.ItemKind] = map[string]bool{}
		}
		day.answered[answer.ItemKind][answer.ItemKey] = true
		if answer.ItemKind == domain.ItemShadow {
			done[answer.ItemKey] = true
		} else if answer.InputMode != study.InputSpoken {
			day.Drills++
		}
	}
	day.Shadowed = len(done)
	if h.shadowing != nil {
		day.ShadowRound = h.shadowing(ctx, userID, now, done)
	}
	if h.aiAvailable(ctx, userID, domain.AILive) && h.missions != nil {
		spoke, err := h.missions.PracticedMission(ctx, userID, start)
		if err != nil {
			slog.WarnContext(ctx, "failed to load speaking mission history", "error", err)
		} else if plans := h.liveMissions(ctx, userID, now); len(plans) > 0 {
			day.Mission = plans[0].ID
			day.Spoke = spoke
		}
	}
	if h.aiAvailable(ctx, userID, domain.AIRolePlay) {
		lines, err := h.ai.Uses(ctx, ai.Call{UserID: userID, Now: now}, domain.AIRolePlay)
		if err != nil {
			slog.WarnContext(ctx, "failed to load today's role-play use", "error", err)
		}
		day.rolePlayLines = lines
	}
	return day
}

// MissionHistory reports whether userID had a real speaking-mission exchange
// at or after since.
type MissionHistory interface {
	PracticedMission(ctx context.Context, userID int64, since time.Time) (bool, error)
}

func drillPace(answers []study.AnswerRecord) int {
	var gaps []int
	var previous time.Time
	for _, answer := range answers {
		if answer.ItemKind == domain.ItemShadow || answer.InputMode == study.InputSpoken {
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
