package webapp

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

type lessonStepView struct {
	Kind    string
	Count   int
	Goal    int
	CatchUp *catchUpView `json:",omitempty"`
}

type catchUpView struct {
	Course int64
	Lesson int
	Volume int
	Unmet  int
}

const (
	lessonMinWords     = 4
	lessonMinSentences = 4
)

const (
	lessonWordGoal     = 5
	lessonDrillGoal    = 3
	lessonRolePlayGoal = 3
)

func (h *Handler) catchUpWords(steps []lessonStepView, s course.Series, p progress.Words, day *learningDay) []lessonStepView {
	current := s.Current()
	for _, key := range current.Keys(current.Reached().Number, true, h.words.Key) {
		if !p.Met(key) {
			return steps
		}
	}
	c, l, unmet, ok := s.FirstUnmet(h.words.Key, p.Met)
	if !ok || len(c.Keys(l.Number, false, h.words.Key)) < lessonMinWords {
		return steps
	}
	keys := c.Keys(l.Number, true, h.words.Key)
	done := 0
	for _, key := range keys {
		if day.answered[h.words.Kind][key] {
			done++
		}
	}
	_, volume := course.SeriesOf(c)
	step := lessonStepView{Kind: "words", Count: done, Goal: min(lessonWordGoal, len(keys)), CatchUp: &catchUpView{Course: c.ID, Lesson: l.Number, Volume: volume, Unmet: unmet}}
	if len(steps) > 0 && steps[0].Kind == "words" {
		steps[0] = step
		return steps
	}
	return append([]lessonStepView{step}, steps...)
}

func (h *Handler) lessonPath(c course.Course, lesson int, day *learningDay, rolePlay bool) []lessonStepView {
	var steps []lessonStepView
	add := func(kind string, itemKind study.ItemKind, keys []string, minimum, goal int) {
		if _, offered := h.drill(itemKind); !offered || len(keys) < max(minimum, 1) {
			return
		}
		done := 0
		for _, key := range keys {
			if day.answered[itemKind][key] {
				done++
			}
		}
		steps = append(steps, lessonStepView{Kind: kind, Count: done, Goal: min(goal, len(keys))})
	}
	add("words", h.words.Kind, c.Keys(lesson, true, h.words.Key), lessonMinWords, lessonWordGoal)
	var keys []string
	for _, g := range h.catalog.CourseGrammar(c, lesson, true) {
		keys = append(keys, g.ItemKey())
	}
	add("grammar", domain.ItemGrammar, keys, 1, lessonDrillGoal)
	keys = nil
	for _, s := range c.Sentences(lesson, true) {
		keys = append(keys, s.ItemKey())
	}
	add("sentences", domain.ItemSentence, keys, lessonMinSentences, lessonDrillGoal)
	keys = nil
	for _, o := range h.catalog.CourseOrders(c, lesson, true) {
		keys = append(keys, o.ItemKey())
	}
	add("order", domain.ItemOrder, keys, 1, lessonDrillGoal)
	if rolePlay {
		steps = append(steps, lessonStepView{Kind: "rolePlay", Count: day.rolePlayLines, Goal: lessonRolePlayGoal})
	}
	return steps
}
