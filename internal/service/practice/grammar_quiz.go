package practice

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// GrammarQuestion blanks one grammar point in a textbook sentence and asks for
// the form that fills it, with the sentence's translation as the clue.
type GrammarQuestion struct {
	Point   domain.GrammarPoint
	Example domain.GrammarBlank
	Answer  string
	Options []string
}

// GrammarPickFunc selects, from the pool, the index of the point to ask.
// Out of range means nothing is eligible.
type GrammarPickFunc func(pool []domain.CourseGrammar) int

// FocusGrammarPicker selects the point whose ItemKey equals key. Used by retry
// links and the review queue.
func FocusGrammarPicker(key string) GrammarPickFunc {
	return func(pool []domain.CourseGrammar) int {
		for i, g := range pool {
			if g.ItemKey() == key {
				return i
			}
		}
		return -1
	}
}

// GrammarPicker asks the scheduler which grammar point to quiz next.
func (s *Scheduler) GrammarPicker(ctx context.Context, userID int64, now time.Time) GrammarPickFunc {
	return func(pool []domain.CourseGrammar) int {
		keys := make([]string, len(pool))
		for i, g := range pool {
			keys[i] = g.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemGrammar, domain.GrammarFill, keys, now))
	}
}

// GenerateGrammar asks about g with one of its sentences at random. ok is false
// when g has no sentence or too few wrong forms to offer.
func GenerateGrammar(g domain.CourseGrammar) (GrammarQuestion, bool) {
	if len(g.Examples) == 0 {
		return GrammarQuestion{}, false
	}
	// A repeated frame would ask the same question twice with two right answers.
	asked := make([]domain.GrammarBlank, 0, len(g.Examples))
	for _, e := range g.Examples {
		if !e.Repeat {
			asked = append(asked, e)
		}
	}
	e := asked[rand.IntN(len(asked))]
	distractors := g.Point.Distractors(e.Blank)
	if len(distractors) < distractorCount {
		return GrammarQuestion{}, false
	}
	rand.Shuffle(len(distractors), func(i, j int) { distractors[i], distractors[j] = distractors[j], distractors[i] })
	options := append(distractors[:distractorCount:distractorCount], e.Blank)
	shuffleStrings(options)
	return GrammarQuestion{Point: g.Point, Example: e, Answer: e.Blank, Options: options}, true
}
