package webapp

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

type readingView struct {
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
	Known map[string]knownWordsView `json:",omitempty"`
	// Frequent lists the words to learn before reading a long article; only on
	// its own page.
	Frequent []readingWordView `json:",omitempty"`
	// Story says whether the AI can write a text for the learner; nil where it
	// cannot be asked to.
	Story *storyOffer `json:",omitempty"`
}

func (h *Handler) handleReading(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	source := r.URL.Query().Get("source")
	sources := h.reading.Sources()
	if course, ok := h.courseShadowFeed(r.Context(), userID); ok && len(course.Articles) > 0 {
		sources = append(sources, course.Source)
	}
	if h.keepsOwnTexts(userID) {
		sources = append(sources, ownReadingSource)
	}
	if source == "" && len(sources) > 0 {
		source = sources[0].ID
	}
	feed, err := h.readingFeed(r.Context(), userID, source)
	if errors.Is(err, reading.ErrSource) {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "Unknown reading source.", "未知的文章來源。"))
		return
	}
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	// The reading tutor never sees a learner's textbook.
	view := readingView{Sources: sources, Feed: feed, AIAllowed: source != courseShadowSource && h.aiAvailable(r.Context(), userID, domain.AIReading)}
	if (source == "n5" || source == courseShadowSource) && h.scheduler != nil {
		view.ShadowDue, err = h.shadowDue(r, userID, feed, time.Now())
		view.ShadowEnabled = err == nil
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load due shadowing sentences; shadowing is off for this page", "error", err)
		}
		view.ReviewShadow = r.URL.Query().Get("shadow") == "due"
	}
	id := r.URL.Query().Get("id")
	if view.ShadowEnabled && r.URL.Query().Get("shadow") == "daily" {
		if day := h.learningDay(r, userID, h.learnerNow(r, userID, time.Now())); day != nil && day.ShadowSource == source {
			id = day.Article
			view.DailyShadow = day.Sentences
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
			renderUserError(w, r, http.StatusNotFound, localeText(r, "This article is no longer in the current source list. Please return to the list and pick another article.", "這篇文章已不在目前的來源清單，請回文章列表選擇其他文章。"))
			return
		}
	}
	if view.Article != nil {
		view.SentenceAudio = make([]string, len(view.Article.Sentences))
		for i, sent := range view.Article.Sentences {
			if source == courseShadowSource {
				view.SentenceAudio[i] = h.catalog.ExampleAudio(domain.PlainSegments(sent))
			} else {
				view.SentenceAudio[i] = h.catalog.ReadingAudio(source, view.Article.ID, view.Article.Revision, i, domain.PlainSegments(sent))
			}
		}
		if source == courseShadowSource || source == ownTextSource {
			article := h.withRuby(r.Context(), *view.Article)
			view.Article = &article
		}
	}
	measured := feed.Articles
	if view.Article != nil {
		measured = []reading.Article{*view.Article}
	}
	view.Known = map[string]knownWordsView{}
	for id, words := range h.knownWords(r.Context(), userID, measured) {
		view.Known[id] = words.knownWordsView
		if view.Article != nil {
			view.Frequent = frequentWordViews(words.frequent(), webpart.RequestLocale(r) == "en")
		}
	}
	if source == ownTextSource && view.Article == nil {
		view.Story = h.storyOffer(r, userID)
	}
	// Article bodies are only needed for the reader, not the list payload.
	view.Feed.Articles = append([]reading.Article{}, feed.Articles...)
	for i := range view.Feed.Articles {
		view.Feed.Articles[i].Sentences = nil
		view.Feed.Articles[i].Translations = nil
		view.Feed.Articles[i].TranslationsEN = nil
	}
	if err := h.render(w, r, "reading", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading", "error", err)
	}
}

// readingFeed loads a source: one the app offers everyone, or one made of the
// learner's textbook or their own texts.
func (h *Handler) readingFeed(ctx context.Context, userID int64, source string) (reading.Feed, error) {
	switch source {
	case courseShadowSource:
		feed, ok := h.courseShadowFeed(ctx, userID)
		if !ok || len(feed.Articles) == 0 {
			return feed, reading.ErrSource
		}
		return feed, nil
	case ownTextSource:
		if !h.keepsOwnTexts(userID) {
			return reading.Feed{}, reading.ErrSource
		}
		return h.ownTextFeed(ctx, userID)
	}
	feed, err := h.reading.Load(ctx, source)
	if err != nil {
		return feed, fmt.Errorf("load reading source %q: %w", source, err)
	}
	return feed, nil
}

// findArticle returns one article of a source, or renders why it cannot.
func (h *Handler) findArticle(w http.ResponseWriter, r *http.Request, userID int64, source, id string) (reading.Article, bool) {
	feed, err := h.readingFeed(r.Context(), userID, source)
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	i := slices.IndexFunc(feed.Articles, func(a reading.Article) bool { return a.ID == id })
	if i < 0 {
		renderUserError(w, r, http.StatusNotFound, localeText(r, "This article is no longer in the current source list. Please return to the list and pick another article.", "這篇文章已不在目前的來源清單，請回文章列表選擇其他文章。"))
		return reading.Article{}, false
	}
	return feed.Articles[i], true
}

// readingHas reports whether the app offers the reading source id; an app
// for another study language offers none of the built-in Japanese ones.
func (h *Handler) readingHas(id string) bool {
	for _, s := range h.reading.Sources() {
		if s.ID == id {
			return true
		}
	}
	return false
}
