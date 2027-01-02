package japanese

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func (rd readingPages) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	source := r.URL.Query().Get("source")
	sources := rd.reader.Sources()
	if course, ok := rd.courseShadowFeed(r.Context(), userID); ok && len(course.Articles) > 0 {
		sources = append(sources, course.Source)
	}
	if rd.own.Keeps(userID) {
		sources = append(sources, passage.OwnSource)
	}
	if source == "" && len(sources) > 0 {
		source = sources[0].ID
	}
	feed, err := rd.readingFeed(r.Context(), userID, source)
	if errors.Is(err, reading.ErrSource) {
		webpart.RenderUserError(w, r, http.StatusBadRequest, webpart.LocaleText(r, "Unknown reading source.", "未知的文章來源。"))
		return
	}
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	view := passage.View{Sources: sources, Feed: feed, AIAllowed: source != courseShadowSource && rd.AIAvailable(r.Context(), userID, ai.Reading)}
	if (source == "n5" || source == courseShadowSource) && rd.Scheduler() != nil {
		view.ShadowDue, err = rd.shadowDue(r.Context(), userID, feed, time.Now())
		view.ShadowEnabled = err == nil
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load due shadowing sentences; shadowing is off for this page", "error", err)
		}
		view.ReviewShadow = r.URL.Query().Get("shadow") == "due"
	}
	id := r.URL.Query().Get("id")
	if view.ShadowEnabled && r.URL.Query().Get("shadow") == "daily" {
		if round, ok := rd.todaysRound(r, userID); ok && round.ShadowHref == dailyShadowHref(source) {
			id = round.Article
			view.DailyShadow = round.Sentences
		}
	}
	if id != "" {
		for _, article := range feed.Articles {
			if article.ID == id {
				view.Article = &article
				break
			}
		}
		if view.Article == nil {
			passage.RenderGone(w, r)
			return
		}
	}
	if view.Article != nil {
		view.SentenceAudio = make([]string, len(view.Article.Sentences))
		for i, sent := range view.Article.Sentences {
			if source == courseShadowSource {
				view.SentenceAudio[i] = rd.catalog.ExampleAudio(domain.PlainSegments(sent))
			} else {
				view.SentenceAudio[i] = rd.catalog.ReadingAudio(source, view.Article.ID, view.Article.Revision, i, domain.PlainSegments(sent))
			}
		}
		if source == courseShadowSource || source == passage.OwnSourceID {
			article := rd.withRuby(r.Context(), *view.Article)
			view.Article = &article
		}
	}
	measured := feed.Articles
	if view.Article != nil {
		measured = []reading.Article{*view.Article}
	}
	view.Known = map[string]passage.KnownWords{}
	for id, words := range rd.knownWords(r.Context(), userID, measured) {
		view.Known[id] = words.KnownWords
		if view.Article != nil {
			view.Frequent = frequentWordViews(words.frequent(), webpart.RequestLocale(r) == "en")
		}
	}
	if source == passage.OwnSourceID && view.Article == nil {
		view.Story = rd.storyOffer(r, userID)
	}
	view.Feed = feed.Listed()
	if err := rd.Render(w, r, "reading", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading", "error", err)
	}
}

func (rd readingPages) readingFeed(ctx context.Context, userID int64, source string) (reading.Feed, error) {
	switch source {
	case courseShadowSource:
		feed, ok := rd.courseShadowFeed(ctx, userID)
		if !ok || len(feed.Articles) == 0 {
			return feed, reading.ErrSource
		}
		return feed, nil
	case passage.OwnSourceID:
		if !rd.own.Keeps(userID) {
			return reading.Feed{}, reading.ErrSource
		}
		return rd.own.Feed(ctx, userID)
	}
	feed, err := rd.reader.Load(ctx, source)
	if err != nil {
		return feed, fmt.Errorf("load reading source %q: %w", source, err)
	}
	return feed, nil
}

func (rd readingPages) tutoredFeed(ctx context.Context, userID int64, source string) (reading.Feed, error) {
	if source == courseShadowSource {
		return reading.Feed{}, reading.ErrSource
	}
	return rd.readingFeed(ctx, userID, source)
}

func (rd readingPages) findArticle(w http.ResponseWriter, r *http.Request, userID int64, source, id string) (reading.Article, bool) {
	feed, err := rd.readingFeed(r.Context(), userID, source)
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	i := slices.IndexFunc(feed.Articles, func(a reading.Article) bool { return a.ID == id })
	if i < 0 {
		passage.RenderGone(w, r)
		return reading.Article{}, false
	}
	return feed.Articles[i], true
}
