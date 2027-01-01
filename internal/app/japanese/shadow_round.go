package japanese

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func (rd readingPages) shadowRound(ctx context.Context, userID int64, now time.Time, done map[string]bool) webpart.ShadowRound {
	if len(done) >= drill.ShadowGoal {
		source, err := rd.reviewShadowSource(ctx, userID, now)
		if err != nil {
			slog.WarnContext(ctx, "failed to find the reading list with due shadowing sentences", "error", err)
		}
		return webpart.ShadowRound{ShadowHref: shadowListHref(cmp.Or(source, "n5"))}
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
	due, err := rd.shadowDueKeys(ctx, userID, now)
	if err != nil {
		return webpart.ShadowRound{}, fmt.Errorf("load due shadowing sentences: %w", err)
	}
	if feed, ok := rd.courseShadowFeed(ctx, userID); ok {
		if round, ok := chooseArticle(feed.Articles, due, seen, done); ok {
			round.ShadowHref = dailyShadowHref(courseShadowSource)
			return round, nil
		}
	}
	feed, err := rd.reader.Load(ctx, "n5")
	if err != nil {
		return webpart.ShadowRound{}, fmt.Errorf("load n5 reading feed: %w", err)
	}
	round, ok := chooseArticle(feed.Articles, due, seen, done)
	if ok {
		round.ShadowHref = dailyShadowHref("n5")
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

func chooseArticle(articles []reading.Article, due map[string]bool, seen map[string]struct{}, done map[string]bool) (webpart.ShadowRound, bool) {
	passages := make([][]string, len(articles))
	for p, a := range articles {
		for i := range a.Sentences {
			passages[p] = append(passages[p], shadowKey(a, i))
		}
	}
	p, sentences, ok := drill.PickShadow(passages, due, seen, done)
	if !ok {
		return webpart.ShadowRound{}, false
	}
	return webpart.ShadowRound{Article: articles[p].ID, Title: articles[p].Title, Sentences: sentences}, true
}

func shadowListHref(source string) string { return "/ui/reading?source=" + source }

func dailyShadowHref(source string) string { return shadowListHref(source) + "&shadow=daily" }
