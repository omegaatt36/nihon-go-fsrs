package progress

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// CourseWords says which drill asks the words of courses, and by which key.
type CourseWords struct {
	Kind study.ItemKind
	Key  course.EntryKey
}

// WordReader reads what a learner knows. A store that keeps marks already has these
// methods; one without marks returns none from MarksFor.
type WordReader interface {
	study.MarkReader
	LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
	IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
}

// Words is what a learner knows of one drill's items, by item key.
type Words struct {
	Learned    map[string]struct{}
	Introduced map[string]struct{}
	Marks      map[string]string
}

// LoadWords reads the learner's progress with every item of kind.
func LoadWords(ctx context.Context, r WordReader, userID int64, kind study.ItemKind) (Words, error) {
	learned, err := r.LearnedKeys(ctx, userID, kind)
	if err != nil {
		return Words{}, fmt.Errorf("load learned words: %w", err)
	}
	introduced, err := r.IntroducedKeys(ctx, userID, kind)
	if err != nil {
		return Words{}, fmt.Errorf("load met words: %w", err)
	}
	marks, err := r.MarksFor(ctx, userID)
	if err != nil {
		return Words{}, fmt.Errorf("load word marks: %w", err)
	}
	return Words{Learned: learned, Introduced: introduced, Marks: marks}, nil
}

// IsLearned counts an item the learner marked as known, even one never asked.
func (w Words) IsLearned(key string) bool {
	_, ok := w.Learned[key]
	return ok || w.Marks[key] == study.MarkKnown
}

func (w Words) IsLearning(key string) bool {
	_, ok := w.Introduced[key]
	return ok && !w.IsLearned(key)
}

// Met reports whether the item is learned or was asked before.
func (w Words) Met(key string) bool {
	_, ok := w.Introduced[key]
	return ok || w.IsLearned(key)
}

// Count splits keys into three groups that add up to all of them.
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
