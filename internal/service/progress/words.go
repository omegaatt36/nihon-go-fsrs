package progress

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type CourseWords struct {
	Kind study.ItemKind
	Key  course.EntryKey
}

type WordReader interface {
	LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
	IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
	MarksFor(ctx context.Context, userID int64) map[string]string
}

type Words struct {
	Learned    map[string]struct{}
	Introduced map[string]struct{}
	Marks      map[string]string
}

func LoadWords(ctx context.Context, r WordReader, userID int64, kind study.ItemKind) (Words, error) {
	learned, err := r.LearnedKeys(ctx, userID, kind)
	if err != nil {
		return Words{}, fmt.Errorf("load learned words: %w", err)
	}
	introduced, err := r.IntroducedKeys(ctx, userID, kind)
	if err != nil {
		return Words{}, fmt.Errorf("load met words: %w", err)
	}
	return Words{Learned: learned, Introduced: introduced, Marks: r.MarksFor(ctx, userID)}, nil
}

func (w Words) IsLearned(key string) bool {
	_, ok := w.Learned[key]
	return ok || w.Marks[key] == domain.MarkKnown
}

func (w Words) IsLearning(key string) bool {
	_, ok := w.Introduced[key]
	return ok && !w.IsLearned(key)
}

func (w Words) Met(key string) bool {
	_, ok := w.Introduced[key]
	return ok || w.IsLearned(key)
}

func (w Words) Count(keys []string) (learned, learning, unseen int) {
	for _, key := range keys {
		switch {
		case w.IsLearned(key):
			learned++
		case w.IsLearning(key):
			learning++
		default:
			unseen++
		}
	}
	return learned, learning, unseen
}
