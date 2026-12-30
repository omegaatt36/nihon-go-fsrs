package japanese

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type host struct {
	webpart.Host
	catalog *domain.Catalog
}

func (h host) TextbookScope(ctx context.Context, userID int64) (domain.TextbookScope, bool) {
	series, ok := h.FocusedSeries(ctx, userID)
	if !ok {
		return domain.TextbookScope{}, false
	}
	return domain.ScopeFor(series), true
}

func (h host) CourseFilter(ctx context.Context, userID int64, scope webpart.CourseScope, base domain.WordFilter) (domain.WordFilter, bool, error) {
	c, found, err := h.Course(ctx, userID, scope.Course)
	if err != nil || !found {
		return nil, found, err
	}
	keep := map[string]bool{}
	for _, k := range c.Keys(scope.Lesson, scope.Only, domain.CourseEntryKey) {
		keep[k] = true
	}
	return func(pool []domain.Word) []domain.Word {
		if base != nil {
			pool = base(pool)
		}
		kept := make([]domain.Word, 0, len(keep))
		for _, w := range pool {
			if keep[w.ItemKey()] {
				kept = append(kept, w)
			}
		}
		return kept
	}, true, nil
}

func (h host) ownWords(ctx context.Context, userID int64) []domain.Word {
	words, err := h.OwnWords(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load a learner's own words", "error", err)
	}
	return words
}

func (h host) OwnWords(ctx context.Context, userID int64) ([]domain.Word, error) {
	courses, err := h.Courses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load courses for their own words: %w", err)
	}
	entryByKey := make(map[string]course.Entry)
	for _, c := range courses {
		for _, l := range c.Lessons {
			for _, e := range l.Entries {
				if e.ItemKey != "" {
					continue
				}
				key := domain.CourseEntryKey(e)
				if key == "" {
					continue
				}
				if _, exists := entryByKey[key]; !exists {
					entryByKey[key] = e
				}
			}
		}
	}
	words := slices.DeleteFunc(domain.OwnWords(courses), func(w domain.Word) bool {
		_, listed := h.catalog.FindWord(w.ItemKey())
		return listed
	})
	for i := range words {
		if entry, ok := entryByKey[words[i].ItemKey()]; ok {
			words[i].Audio, words[i].PitchDemoAudio, words[i].PitchDemoText = h.catalog.CourseEntryAudio(entry)
		}
		if words[i].Audio == "" {
			audio, demoAudio, demoText := h.catalog.CourseEntryAudio(course.Entry{Word: words[i].Kanji, Reading: words[i].Kana})
			if audio != "" {
				words[i].Audio = audio
			}
			if words[i].PitchDemoAudio == "" && demoAudio != "" {
				words[i].PitchDemoAudio, words[i].PitchDemoText = demoAudio, demoText
			}
		}
	}
	return words, nil
}

func (h host) FindWord(ctx context.Context, userID int64, key string) (domain.Word, bool) {
	if w, ok := h.catalog.FindWord(key); ok {
		return w, true
	}
	for _, w := range h.ownWords(ctx, userID) {
		if w.ItemKey() == key {
			return w, true
		}
	}
	return domain.Word{}, false
}
