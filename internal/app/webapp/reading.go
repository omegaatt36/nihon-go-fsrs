package webapp

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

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
}

func (h *Handler) handleReading(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	source := r.URL.Query().Get("source")
	if source == "" {
		source = "n5"
	}
	feed, err := h.reading.Load(r.Context(), source)
	if errors.Is(err, reading.ErrSource) {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "Unknown reading source.", "未知的文章來源。"))
		return
	}
	if err != nil {
		slog.WarnContext(r.Context(), "reading source unavailable", "source", source, "error", err)
	}
	view := readingView{Sources: h.reading.Sources(), Feed: feed, AIAllowed: h.aiAvailable(userID, domain.AIReading)}
	if source == "n5" && h.scheduler != nil {
		view.ShadowDue, err = h.shadowDue(r, userID, feed, time.Now())
		view.ShadowEnabled = err == nil
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load due shadowing sentences; shadowing is off for this page", "error", err)
		}
		view.ReviewShadow = r.URL.Query().Get("shadow") == "due"
	}
	id := r.URL.Query().Get("id")
	if view.ShadowEnabled && r.URL.Query().Get("shadow") == "daily" {
		if day := h.learningDay(r, userID, h.learnerNow(r, userID, time.Now())); day != nil {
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
			view.SentenceAudio[i] = h.catalog.ReadingAudio(source, view.Article.ID, view.Article.Revision, i, domain.PlainSegments(sent))
		}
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
