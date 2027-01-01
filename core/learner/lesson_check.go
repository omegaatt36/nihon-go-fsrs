// Package learner holds what an app keeps about a learner besides their cards: corrections
// and mistakes, lesson checks, milestones, texts to read, memory aids, preferences and
// reminder times. Each has a store interface, and an app writes the ones it uses.
package learner

import (
	"context"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	// LessonCheckSize is how many questions a full check asks.
	LessonCheckSize = 10
	// LessonCheckPassPercent is the share of right answers that passes a check.
	LessonCheckPassPercent = 80
	// LessonCheckMinItems is the fewest questions worth a check.
	LessonCheckMinItems = 4
	// UntestedPerDay is how many items that a passed check never asked join the due review in
	// a day, beside the learner's daily limit.
	UntestedPerDay = 10
)

// LessonCheckItem is one question of a check.
type LessonCheckItem struct {
	Kind    study.ItemKind
	ItemKey string
}

// LessonCheckPart is what a check may ask from one drill.
type LessonCheckPart struct {
	Kind study.ItemKind
	Keys []string
	// Most is how many of the questions may come from this drill.
	Most int
}

// PickLessonCheck draws up to LessonCheckSize questions, the same ones for the same seed.
// Earlier parts choose first, so put the drill that fills the rest last. It returns nil
// for a lesson with fewer than LessonCheckMinItems questions.
func PickLessonCheck(seed uint64, parts ...LessonCheckPart) []LessonCheckItem {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var items []LessonCheckItem
	for _, part := range parts {
		keys := slices.Clone(part.Keys)
		rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		for _, key := range keys[:min(part.Most, LessonCheckSize-len(items), len(keys))] {
			items = append(items, LessonCheckItem{Kind: part.Kind, ItemKey: key})
		}
	}
	if len(items) < LessonCheckMinItems {
		return nil
	}
	rng.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	return items
}

// LessonCheckScore counts the first answer to each question.
func LessonCheckScore(items []LessonCheckItem, answers []study.AnswerRecord) (correct, answered int) {
	asked := make(map[LessonCheckItem]bool, len(items))
	for _, it := range items {
		asked[it] = false
	}
	for _, a := range answers {
		it := LessonCheckItem{Kind: a.ItemKind, ItemKey: a.ItemKey}
		done, ok := asked[it]
		if !ok || done {
			continue
		}
		asked[it] = true
		answered++
		if a.Correct {
			correct++
		}
	}
	return correct, answered
}

// LessonCheck is the learner's result at the end of a lesson.
type LessonCheck struct {
	CourseID int64
	Lesson   int
	Correct  int
	Total    int
	// PassedAt is the first pass, and stays after a worse try.
	PassedAt time.Time
}

func LessonCheckPasses(correct, total int) bool {
	return total > 0 && correct*100 >= LessonCheckPassPercent*total
}

func (c LessonCheck) Passed() bool {
	return !c.PassedAt.IsZero()
}

type LessonCheckStore interface {
	// SaveLessonCheck keeps the better of the new result and the saved one, and returns it.
	SaveLessonCheck(ctx context.Context, userID int64, c LessonCheck, now time.Time) (LessonCheck, error)
	// LessonChecks returns a course's results by lesson number.
	LessonChecks(ctx context.Context, userID, courseID int64) (map[int]LessonCheck, error)
}
