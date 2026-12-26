package domain

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// A lesson check asks at most this many questions and passes at this share of
// first answers right. A lesson with fewer than LessonCheckMinItems items to
// ask has no check, since a handful of questions says little.
const (
	LessonCheckSize        = 10
	LessonCheckPassPercent = 80
	LessonCheckMinItems    = 4
)

// Lesson check quotas beyond words; words fill whatever the others leave.
const (
	lessonCheckSentences = 2
	lessonCheckGrammar   = 1
	lessonCheckOrders    = 1
)

// LessonCheckItem is one question of a lesson check: the item of a drill it
// asks about.
type LessonCheckItem struct {
	Kind    study.ItemKind
	ItemKey string
}

// LessonCheckPool holds a lesson's item keys by drill, in lesson order.
type LessonCheckPool struct {
	// WordKind is the drill that asks Words.
	WordKind  study.ItemKind
	Words     []string
	Sentences []string
	Grammar   []string
	Orders    []string
}

// Pick chooses one check's questions: a few sentences, a grammar point and a
// word-order question when the lesson has them, and words for the rest, all in
// a shuffled order. The same seed picks the same questions, so a check started
// once asks the same items on every request.
func (p LessonCheckPool) Pick(seed uint64) []LessonCheckItem {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	take := func(kind study.ItemKind, keys []string, n int) []LessonCheckItem {
		keys = append([]string(nil), keys...)
		rng.Shuffle(len(keys), func(i, j int) { keys[i], keys[j] = keys[j], keys[i] })
		out := make([]LessonCheckItem, 0, min(n, len(keys)))
		for _, key := range keys[:min(n, len(keys))] {
			out = append(out, LessonCheckItem{Kind: kind, ItemKey: key})
		}
		return out
	}
	var items []LessonCheckItem
	items = append(items, take(ItemSentence, p.Sentences, lessonCheckSentences)...)
	items = append(items, take(ItemGrammar, p.Grammar, lessonCheckGrammar)...)
	items = append(items, take(ItemOrder, p.Orders, lessonCheckOrders)...)
	items = append(items, take(p.WordKind, p.Words, LessonCheckSize-len(items))...)
	if len(items) < LessonCheckMinItems {
		return nil
	}
	rng.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	return items
}

// LessonCheckScore grades a check from the answers given since it started:
// only the first answer to each item counts, so an in-round retry of a miss
// cannot turn it into a pass. Answered counts the items answered at all.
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

// LessonCheck is a learner's best finished check of one lesson.
type LessonCheck struct {
	CourseID int64
	Lesson   int
	Correct  int
	Total    int
	// PassedAt is when the learner first passed it; zero when they have not.
	PassedAt time.Time
}

// LessonCheckPasses reports whether correct of total reaches the pass mark.
func LessonCheckPasses(correct, total int) bool {
	return total > 0 && correct*100 >= LessonCheckPassPercent*total
}

// Passed reports whether the learner has passed this lesson's check.
func (c LessonCheck) Passed() bool {
	return !c.PassedAt.IsZero()
}

// LessonCheckStore keeps each learner's best finished check per lesson.
type LessonCheckStore interface {
	// SaveLessonCheck records a finished check of c.CourseID's c.Lesson at
	// now. The stored result keeps the better score, and the first pass
	// keeps its time. It returns the stored result.
	SaveLessonCheck(ctx context.Context, userID int64, c LessonCheck, now time.Time) (LessonCheck, error)
	// LessonChecks lists userID's results for one course by lesson number.
	LessonChecks(ctx context.Context, userID, courseID int64) (map[int]LessonCheck, error)
}
