package domain

import (
	"context"
	"math/rand/v2"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const (
	LessonCheckSize        = 10
	LessonCheckPassPercent = 80
	LessonCheckMinItems    = 4
)

const (
	lessonCheckSentences = 2
	lessonCheckGrammar   = 1
	lessonCheckOrders    = 1
)

type LessonCheckItem struct {
	Kind    study.ItemKind
	ItemKey string
}

type LessonCheckPool struct {
	WordKind  study.ItemKind
	Words     []string
	Sentences []string
	Grammar   []string
	Orders    []string
}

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

type LessonCheck struct {
	CourseID int64
	Lesson   int
	Correct  int
	Total    int
	PassedAt time.Time
}

func LessonCheckPasses(correct, total int) bool {
	return total > 0 && correct*100 >= LessonCheckPassPercent*total
}

func (c LessonCheck) Passed() bool {
	return !c.PassedAt.IsZero()
}

type LessonCheckStore interface {
	SaveLessonCheck(ctx context.Context, userID int64, c LessonCheck, now time.Time) (LessonCheck, error)
	LessonChecks(ctx context.Context, userID, courseID int64) (map[int]LessonCheck, error)
}
