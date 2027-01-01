package jpquiz

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type GrammarQuestion struct {
	Point   course.GrammarPoint
	Example course.GrammarBlank
	Answer  string
	Options []string
}

func GrammarPicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) drill.PickFunc[course.CourseGrammar] {
	return drill.PoolPicker[course.CourseGrammar](ctx, s, userID, domain.ItemGrammar, domain.GrammarFill, now)
}

func askableBlanks(g course.CourseGrammar) []course.GrammarBlank {
	return slices.DeleteFunc(slices.Clone(g.Examples), func(e course.GrammarBlank) bool {
		return e.Repeat || len(g.Point.Distractors(e.Blank)) < drill.DistractorCount
	})
}

func CanAskGrammar(g course.CourseGrammar) bool {
	return len(askableBlanks(g)) > 0
}

func GenerateGrammar(g course.CourseGrammar) (GrammarQuestion, bool) {
	asked := askableBlanks(g)
	if len(asked) == 0 {
		return GrammarQuestion{}, false
	}
	e := asked[rand.IntN(len(asked))]
	distractors := g.Point.Distractors(e.Blank)
	rand.Shuffle(len(distractors), func(i, j int) { distractors[i], distractors[j] = distractors[j], distractors[i] })
	options := append(distractors[:drill.DistractorCount:drill.DistractorCount], e.Blank)
	drill.ShuffleOptions(options)
	return GrammarQuestion{Point: g.Point, Example: e, Answer: e.Blank, Options: options}, true
}
