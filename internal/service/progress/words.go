package progress

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// CourseWords is how an app practises the words of its learners' courses.
type CourseWords struct {
	// Kind is the drill that asks them, and so the one their progress is in.
	Kind study.ItemKind
	// Key is an entry's progress key in that drill.
	Key course.EntryKey
}

// WordReader reads what a learner has learned and met among a drill's words.
type WordReader interface {
	LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
	IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error)
	MarksFor(ctx context.Context, userID int64) map[string]string
}

// Words is what the learner has learned and met among one drill's words. A word
// the learner marked 已會 counts as learned: the drills skip it, so it would
// otherwise stay unmet forever.
type Words struct {
	Learned    map[string]struct{}
	Introduced map[string]struct{}
	Marks      map[string]string
}

// LoadWords reads the learner's progress in the word drill kind.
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

// IsLearned counts a word marked 已會 as learned.
func (w Words) IsLearned(key string) bool {
	_, ok := w.Learned[key]
	return ok || w.Marks[key] == domain.MarkKnown
}

// IsLearning reports a word the learner has met but not learned yet.
func (w Words) IsLearning(key string) bool {
	_, ok := w.Introduced[key]
	return ok && !w.IsLearned(key)
}

// Met reports whether the learner has started a word or marked it known.
func (w Words) Met(key string) bool {
	_, ok := w.Introduced[key]
	return ok || w.IsLearned(key)
}

// Count splits keys into learned, being learned and not yet met.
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
