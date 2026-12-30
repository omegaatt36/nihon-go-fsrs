package jpquiz

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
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

func GenerateGrammar(g course.CourseGrammar) (GrammarQuestion, bool) {
	if len(g.Examples) == 0 {
		return GrammarQuestion{}, false
	}
	asked := make([]course.GrammarBlank, 0, len(g.Examples))
	for _, e := range g.Examples {
		if !e.Repeat {
			asked = append(asked, e)
		}
	}
	e := asked[rand.IntN(len(asked))]
	distractors := g.Point.Distractors(e.Blank)
	if len(distractors) < drill.DistractorCount {
		return GrammarQuestion{}, false
	}
	rand.Shuffle(len(distractors), func(i, j int) { distractors[i], distractors[j] = distractors[j], distractors[i] })
	options := append(distractors[:drill.DistractorCount:drill.DistractorCount], e.Blank)
	drill.ShuffleOptions(options)
	return GrammarQuestion{Point: g.Point, Example: e, Answer: e.Blank, Options: options}, true
}
