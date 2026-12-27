package japanese

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const courseShadowSource = "course"

const courseArticlePrefix = "course-"

func (rd readingPages) courseShadowFeed(ctx context.Context, userID int64) (reading.Feed, bool) {
	series, ok := rd.FocusedSeries(ctx, userID)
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
			if rd.Catalog().ExampleAudio(ex.Target) == "" {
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

func articleRevision(a reading.Article) string {
	sum := sha256.New()
	for _, sentence := range a.Sentences {
		_, _ = fmt.Fprintf(sum, "%q\n", domain.PlainSegments(sentence))
	}
	return hex.EncodeToString(sum.Sum(nil)[:12])
}

func (rd readingPages) withRuby(ctx context.Context, a reading.Article) reading.Article {
	sentences := make([][]domain.RubySegment, len(a.Sentences))
	for i, sentence := range a.Sentences {
		sentences[i] = sentence
		if segs := rd.SentenceRuby(ctx, domain.PlainSegments(sentence)); segs != nil {
			sentences[i] = segs
		}
	}
	a.Sentences = sentences
	return a
}

func (rd readingPages) shadowFeed(ctx context.Context, userID int64, articleID string) (reading.Feed, error) {
	if strings.HasPrefix(articleID, courseArticlePrefix) {
		feed, _ := rd.courseShadowFeed(ctx, userID)
		return feed, nil
	}
	feed, err := rd.reader.Load(ctx, "n5")
	if err != nil {
		return reading.Feed{}, fmt.Errorf("load n5 reading feed: %w", err)
	}
	return feed, nil
}
