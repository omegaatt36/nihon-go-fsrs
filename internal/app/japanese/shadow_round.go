package japanese

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const shadowGoal = 3

func (rd readingPages) shadowRound(ctx context.Context, userID int64, now time.Time, done map[string]bool) webpart.ShadowRound {
	if len(done) >= shadowGoal {
		source, err := rd.reviewShadowSource(ctx, userID, now)
		if err != nil {
			slog.WarnContext(ctx, "failed to find the reading list with due shadowing sentences", "error", err)
		}
		return webpart.ShadowRound{ShadowSource: source}
	}
	round, err := rd.pickShadowRound(ctx, userID, now, done)
	if err != nil {
		slog.WarnContext(ctx, "failed to pick today's shadowing sentences", "error", err)
	}
	return round
}

func (rd readingPages) todaysRound(r *http.Request, userID int64) (webpart.ShadowRound, bool) {
	ctx := r.Context()
	now := rd.LocalTime(ctx, userID, time.Now())
	answers, err := rd.Scheduler().AnswersSince(ctx, userID, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	if err != nil {
		slog.WarnContext(ctx, "failed to load today's answers", "error", err)
		return webpart.ShadowRound{}, false
	}
	done := map[string]bool{}
	for _, answer := range answers {
		if answer.ItemKind == domain.ItemShadow {
			done[answer.ItemKey] = true
		}
	}
	return rd.shadowRound(ctx, userID, now, done), true
}

func (rd readingPages) pickShadowRound(ctx context.Context, userID int64, now time.Time, done map[string]bool) (webpart.ShadowRound, error) {
	seen, err := rd.Scheduler().IntroducedKeys(ctx, userID, domain.ItemShadow)
	if err != nil {
		return webpart.ShadowRound{}, fmt.Errorf("load introduced shadowing sentences: %w", err)
	}
	if feed, ok := rd.courseShadowFeed(ctx, userID); ok && len(feed.Articles) > 0 {
		due, err := rd.shadowDue(ctx, userID, feed, now)
		if err != nil {
			return webpart.ShadowRound{}, fmt.Errorf("load due textbook shadowing sentences: %w", err)
		}
		if round, ok := chooseArticle(feed.Articles, due, seen, done); ok {
			round.ShadowSource = courseShadowSource
			return round, nil
		}
	}
	feed, err := rd.reader.Load(ctx, "n5")
	if err != nil {
		return webpart.ShadowRound{}, fmt.Errorf("load n5 reading feed: %w", err)
	}
	due, err := rd.shadowDue(ctx, userID, feed, now)
	if err != nil {
		return webpart.ShadowRound{}, fmt.Errorf("load due shadowing sentences: %w", err)
	}
	round, ok := chooseArticle(feed.Articles, due, seen, done)
	if ok {
		round.ShadowSource = "n5"
	}
	return round, nil
}

func (rd readingPages) reviewShadowSource(ctx context.Context, userID int64, now time.Time) (string, error) {
	course, hasCourse := rd.courseShadowFeed(ctx, userID)
	hasCourse = hasCourse && len(course.Articles) > 0
	fallback := ""
	if hasCourse {
		fallback = courseShadowSource
		due, err := rd.shadowDue(ctx, userID, course, now)
		if err != nil {
			return fallback, fmt.Errorf("load due textbook shadowing sentences: %w", err)
		}
		if len(due) > 0 {
			return courseShadowSource, nil
		}
	}
	feed, err := rd.reader.Load(ctx, "n5")
	if err != nil {
		return fallback, fmt.Errorf("load n5 reading feed: %w", err)
	}
	due, err := rd.shadowDue(ctx, userID, feed, now)
	if err != nil {
		return fallback, fmt.Errorf("load due shadowing sentences: %w", err)
	}
	if len(due) > 0 {
		return "n5", nil
	}
	return fallback, nil
}

func chooseArticle(articles []reading.Article, due map[string][]int, seen map[string]struct{}, done map[string]bool) (webpart.ShadowRound, bool) {
	var round webpart.ShadowRound
	left := shadowGoal - len(done)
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
		round = webpart.ShadowRound{Article: a.ID, Title: a.Title, Sentences: queue[:min(left, len(queue))]}
	}
	return round, best >= 0
}
