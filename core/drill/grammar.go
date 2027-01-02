package drill

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// KindGrammar is the drill that leaves a grammar point out of a sentence.
const KindGrammar study.ItemKind = "grammar"

// GrammarFill is the one direction of KindGrammar.
const GrammarFill = "fill"

// DailyGrammar is how many new grammar points CoursePolicy starts a day, beside the
// learner's daily limit.
const DailyGrammar = 1

// GrammarQuestion is a sentence of a grammar point without the words that show it.
type GrammarQuestion struct {
	Point   course.GrammarPoint
	Example course.GrammarBlank
	Answer  string
	Options []string
}

// GrammarPicker picks the next point to ask.
func GrammarPicker(ctx context.Context, s Scheduler, userID int64, now time.Time) PickFunc[course.CourseGrammar] {
	return PoolPicker[course.CourseGrammar](ctx, s, userID, KindGrammar, GrammarFill, now)
}

func askableBlanks(g course.CourseGrammar) []course.GrammarBlank {
	return slices.DeleteFunc(slices.Clone(g.Examples), func(e course.GrammarBlank) bool {
		return e.Repeat || len(g.Point.Distractors(e.Blank)) < DistractorCount
	})
}

// CanAskGrammar reports whether a point has a sentence with enough wrong options.
func CanAskGrammar(g course.CourseGrammar) bool {
	return len(askableBlanks(g)) > 0
}

// GenerateGrammar asks about one of a point's sentences.
func GenerateGrammar(g course.CourseGrammar) (GrammarQuestion, bool) {
	asked := askableBlanks(g)
	if len(asked) == 0 {
		return GrammarQuestion{}, false
	}
	e := asked[rand.IntN(len(asked))]
	distractors := g.Point.Distractors(e.Blank)
	rand.Shuffle(len(distractors), func(i, j int) { distractors[i], distractors[j] = distractors[j], distractors[i] })
	options := append(distractors[:DistractorCount:DistractorCount], e.Blank)
	ShuffleOptions(options)
	return GrammarQuestion{Point: g.Point, Example: e, Answer: e.Blank, Options: options}, true
}
