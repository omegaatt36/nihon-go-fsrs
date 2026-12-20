package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const shadowGoal = 3

type learningDay struct {
	Drills          int
	SecondsPerDrill int
	Shadowed        int
	// ShadowDue counts every due shadow card, matching the bot reminder, even
	// past the day's goal; TotalDue leaves these to the reader.
	ShadowDue int
	// ShadowSource is the reading source of Article: the focused textbook's
	// example sentences when they have clips, otherwise the built-in N5
	// passages.
	ShadowSource string
	Article      string
	Title        string
	Sentences    []int
	Mission      string
	Spoke        bool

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
	if day.Shadowed < shadowGoal {
		if err := h.pickShadowRound(r, userID, now, day, done); err != nil {
			slog.WarnContext(ctx, "failed to pick today's shadowing sentences", "error", err)
		}
	} else if feed, ok := h.courseShadowFeed(ctx, userID); ok && len(feed.Articles) > 0 {
		// Past the goal the step opens the reading list, the textbook's when
		// it has sentences to shadow.
		day.ShadowSource = courseShadowSource
	}
	if h.aiAvailable(userID, domain.AILive) && h.missions != nil {
		spoke, err := h.missions.PracticedMission(ctx, userID, start)
		if err != nil {
			slog.WarnContext(ctx, "failed to load speaking mission history", "error", err)
		} else if plans := h.liveMissions(ctx, userID, now); len(plans) > 0 {
			day.Mission = plans[0].ID
			day.Spoke = spoke
		}
	}
	if h.aiAvailable(userID, domain.AIRolePlay) && h.aiUsage != nil {
		lines, err := h.aiUsage.AIUses(ctx, userID, domain.AIRolePlay, now.Format(time.DateOnly))
		if err != nil {
			slog.WarnContext(ctx, "failed to load today's role-play use", "error", err)
		}
		day.rolePlayLines = lines
	}
	return day
}

// pickShadowRound fills day.Article with today's shadowing sentences. With a
// textbook as the home focus, its example sentences that have clips come
// first, so shadowing follows the book; the built-in N5 passages fill in when
// the book has none and the app offers them. An error leaves the step out of the day rather than
// failing the page.
func (h *Handler) pickShadowRound(r *http.Request, userID int64, now time.Time, day *learningDay, done map[string]bool) error {
	seen, err := h.scheduler.IntroducedKeys(r.Context(), userID, domain.ItemShadow)
	if err != nil {
		return fmt.Errorf("load introduced shadowing sentences: %w", err)
	}
	if feed, ok := h.courseShadowFeed(r.Context(), userID); ok && len(feed.Articles) > 0 {
		due, err := h.shadowDue(r, userID, feed, now)
		if err != nil {
			return fmt.Errorf("load due textbook shadowing sentences: %w", err)
		}
		if day.chooseArticle(feed.Articles, due, seen, done) {
			day.ShadowSource = courseShadowSource
			return nil
		}
	}
	if !h.readingHas("n5") {
		return nil
	}
	feed, err := h.reading.Load(r.Context(), "n5")
	if err != nil {
		return fmt.Errorf("load n5 reading feed: %w", err)
	}
	due, err := h.shadowDue(r, userID, feed, now)
	if err != nil {
		return fmt.Errorf("load due shadowing sentences: %w", err)
	}
	if day.chooseArticle(feed.Articles, due, seen, done) {
		day.ShadowSource = "n5"
	}
	return nil
}

// Keep a short round in one article. Due sentences precede unseen ones.
// When the catalog is exhausted, an early repetition is still useful practice.
// It reports whether any article had a sentence left for today.
func (d *learningDay) chooseArticle(articles []reading.Article, due map[string][]int, seen map[string]struct{}, done map[string]bool) bool {
	best := -1
	for _, a := range articles {
		var scheduled, fresh, extra []int
		isDue := map[int]bool{}
		for _, i := range due[a.ID] {
			isDue[i] = true
		}
		for i := range a.Sentences {
			key := shadowKey(a, i)
			if done[key] {
				continue
			}
			_, introduced := seen[key]
			switch {
			case isDue[i]:
				scheduled = append(scheduled, i)
			case !introduced:
				fresh = append(fresh, i)
			default:
				extra = append(extra, i)
			}
		}
		left := shadowGoal - d.Shadowed
		score := min(left, len(scheduled))*(shadowGoal+1) + min(left, len(fresh))
		if score <= best {
			continue
		}
		queue := append(scheduled, fresh...)
		queue = append(queue, extra...)
		if len(queue) == 0 {
			continue
		}
		best = score
		d.Article = a.ID
		d.Title = a.Title
		d.Sentences = queue[:min(left, len(queue))]
	}
	return best >= 0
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
