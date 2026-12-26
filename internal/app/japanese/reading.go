package japanese

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

type ReadingView struct {
	Sources       []reading.Source
	Feed          reading.Feed
	Article       *reading.Article
	SentenceAudio []string
	AIAllowed     bool
	ShadowEnabled bool
	ShadowDue     map[string][]int
	ReviewShadow  bool
	DailyShadow   []int
	// Known measures the listed articles against the learner's mastered
	// words, by article ID; the reader of one article gets only its own.
	Known map[string]KnownWordsView `json:",omitempty"`
	// Frequent lists the words to learn before reading a long article; only on
	// its own page.
	Frequent []ReadingWordView `json:",omitempty"`
	// Story says whether the AI can write a text for the learner; nil where it
	// cannot be asked to.
	Story *storyOffer `json:",omitempty"`
}

func (rd readingPages) serve(w http.ResponseWriter, r *http.Request, userID int64) {
	source := r.URL.Query().Get("source")
	sources := rd.reader.Sources()
	if course, ok := rd.courseShadowFeed(r.Context(), userID); ok && len(course.Articles) > 0 {
		sources = append(sources, course.Source)
	}
	if rd.keepsOwnTexts(userID) {
		sources = append(sources, ownReadingSource)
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
	// The reading tutor never sees a learner's textbook.
	view := ReadingView{Sources: sources, Feed: feed, AIAllowed: source != courseShadowSource && rd.AIAvailable(r.Context(), userID, domain.AIReading)}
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
		if round, ok := rd.todaysRound(r, userID); ok && round.ShadowSource == source {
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
			webpart.RenderUserError(w, r, http.StatusNotFound, webpart.LocaleText(r, "This article is no longer in the current source list. Please return to the list and pick another article.", "這篇文章已不在目前的來源清單，請回文章列表選擇其他文章。"))
			return
		}
	}
	if view.Article != nil {
		view.SentenceAudio = make([]string, len(view.Article.Sentences))
		for i, sent := range view.Article.Sentences {
			if source == courseShadowSource {
				view.SentenceAudio[i] = rd.Catalog().ExampleAudio(domain.PlainSegments(sent))
			} else {
				view.SentenceAudio[i] = rd.Catalog().ReadingAudio(source, view.Article.ID, view.Article.Revision, i, domain.PlainSegments(sent))
			}
		}
		if source == courseShadowSource || source == ownTextSource {
			article := rd.withRuby(r.Context(), *view.Article)
			view.Article = &article
		}
	}
	measured := feed.Articles
	if view.Article != nil {
		measured = []reading.Article{*view.Article}
	}
	view.Known = map[string]KnownWordsView{}
	for id, words := range rd.knownWords(r.Context(), userID, measured) {
		view.Known[id] = words.KnownWordsView
		if view.Article != nil {
			view.Frequent = frequentWordViews(words.frequent(), webpart.RequestLocale(r) == "en")
		}
	}
	if source == ownTextSource && view.Article == nil {
		view.Story = rd.storyOffer(r, userID)
	}
	// Article bodies are only needed for the reader, not the list payload.
	view.Feed.Articles = append([]reading.Article{}, feed.Articles...)
	for i := range view.Feed.Articles {
		view.Feed.Articles[i].Sentences = nil
		view.Feed.Articles[i].Translations = nil
		view.Feed.Articles[i].TranslationsEN = nil
	}
	if err := rd.Render(w, r, "reading", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading", "error", err)
	}
}

// readingFeed loads a source: one the app offers everyone, or one made of the
// learner's textbook or their own texts.
func (rd readingPages) readingFeed(ctx context.Context, userID int64, source string) (reading.Feed, error) {
	switch source {
	case courseShadowSource:
		feed, ok := rd.courseShadowFeed(ctx, userID)
		if !ok || len(feed.Articles) == 0 {
			return feed, reading.ErrSource
		}
		return feed, nil
	case ownTextSource:
		if !rd.keepsOwnTexts(userID) {
			return reading.Feed{}, reading.ErrSource
		}
		return rd.ownTextFeed(ctx, userID)
	}
	feed, err := rd.reader.Load(ctx, source)
	if err != nil {
		return feed, fmt.Errorf("load reading source %q: %w", source, err)
	}
	return feed, nil
}

// findArticle returns one article of a source, or renders why it cannot.
func (rd readingPages) findArticle(w http.ResponseWriter, r *http.Request, userID int64, source, id string) (reading.Article, bool) {
	feed, err := rd.readingFeed(r.Context(), userID, source)
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	i := slices.IndexFunc(feed.Articles, func(a reading.Article) bool { return a.ID == id })
	if i < 0 {
		webpart.RenderUserError(w, r, http.StatusNotFound, webpart.LocaleText(r, "This article is no longer in the current source list. Please return to the list and pick another article.", "這篇文章已不在目前的來源清單，請回文章列表選擇其他文章。"))
		return reading.Article{}, false
	}
	return feed.Articles[i], true
}
