package webapp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// courseShadowSource is the reading source made of the focused textbook's
// example sentences.
const courseShadowSource = "course"

// courseArticlePrefix starts the article ID of a textbook lesson, which tells
// a shadowing rating which source it belongs to.
const courseArticlePrefix = "course-"

// courseShadowFeed turns the focused textbook's reached lessons into
// shadowing articles, one per lesson, each holding the lesson's example
// sentences that have a clip; a sentence without one has nothing to shadow.
// ok is false when the home focus is not a textbook.
func (h *Handler) courseShadowFeed(ctx context.Context, userID int64) (reading.Feed, bool) {
	series, ok := h.focusedSeries(ctx, userID)
	if !ok {
		return reading.Feed{}, false
	}
	feed := reading.Feed{Source: reading.Source{ID: courseShadowSource, Name: series.Name, Graded: true}}
	for _, r := range series.ReachedLessons() {
		a := reading.Article{
			ID:      fmt.Sprintf("%s%d-%d", courseArticlePrefix, r.Course.ID, r.Lesson.Number),
			Title:   courseArticleTitle(r),
			Authors: []string{},
			Lesson:  r.Lesson.Number,
			Minutes: 1,
		}
		for _, ex := range r.Lesson.Examples {
			if h.catalog.ExampleAudio(ex.Target) == "" {
				continue
			}
			a.Sentences = append(a.Sentences, []domain.RubySegment{{Text: ex.Target}})
			a.Translations = append(a.Translations, ex.Meaning)
		}
		if len(a.Sentences) == 0 {
			continue
		}
		a.Revision = articleRevision(a)
		feed.Articles = append(feed.Articles, a)
	}
	return feed, true
}

func courseArticleTitle(r course.ReachedLesson) string {
	if r.Lesson.Title == "" {
		return r.Course.Title
	}
	return r.Course.Title + " · " + r.Lesson.Title
}

// articleRevision changes whenever the sentences of an article made from the
// learner's own data do, as after a textbook is imported again, so their
// shadowing cards start over rather than point at different text.
func articleRevision(a reading.Article) string {
	sum := sha256.New()
	for _, sentence := range a.Sentences {
		_, _ = fmt.Fprintf(sum, "%q\n", domain.PlainSegments(sentence))
	}
	return hex.EncodeToString(sum.Sum(nil)[:12])
}

// withRuby gives a textbook article's sentences their dictionary readings,
// keeping a sentence plain when the dictionary fails.
func (h *Handler) withRuby(ctx context.Context, a reading.Article) reading.Article {
	sentences := make([][]domain.RubySegment, len(a.Sentences))
	for i, sentence := range a.Sentences {
		sentences[i] = sentence
		if segs := h.sentenceRuby(ctx, domain.PlainSegments(sentence)); segs != nil {
			sentences[i] = segs
		}
	}
	a.Sentences = sentences
	return a
}

// shadowFeed loads the reading feed a shadowing article belongs to.
func (h *Handler) shadowFeed(ctx context.Context, userID int64, articleID string) (reading.Feed, error) {
	if strings.HasPrefix(articleID, courseArticlePrefix) {
		feed, _ := h.courseShadowFeed(ctx, userID)
		return feed, nil
	}
	feed, err := h.reading.Load(ctx, "n5")
	if err != nil {
		return reading.Feed{}, fmt.Errorf("load n5 reading feed: %w", err)
	}
	return feed, nil
}

// liveMissions ranks the speaking missions, preferring the words of the
// lessons the focused textbook has reached.
func (h *Handler) liveMissions(ctx context.Context, userID int64, now time.Time) []practice.Mission {
	scope, _ := h.textbookScope(ctx, userID)
	return h.digester.MissionsFor(ctx, userID, now, scope.Words)
}
