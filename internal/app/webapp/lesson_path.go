package webapp

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// lessonStepView is one step of the day's path through a textbook lesson.
// Count is how many of the lesson's items of that kind were answered today,
// or the role-play lines sent today; the step is done once it reaches Goal.
type lessonStepView struct {
	// Kind is words, grammar, sentences, order or rolePlay.
	Kind  string
	Count int
	Goal  int
	// CatchUp is set on a words step that goes back to an earlier lesson
	// because the current one has no word left to meet.
	CatchUp *catchUpView `json:",omitempty"`
}

// catchUpView is the earlier lesson a words step drills: Course and Lesson
// name it, Volume is its volume number (0 when it has none) and Unmet counts
// its words not yet met. The drill covers that volume's lessons up to it, so
// it has wrong options even when the lesson is short.
type catchUpView struct {
	Course int64
	Lesson int
	Volume int
	Unmet  int
}

// A drill needs this many items to offer wrong options; the course page
// disables a lesson's drill below it too.
const (
	lessonMinWords     = 4
	lessonMinSentences = 4
)

// Goals for one day. A lesson with fewer items asks for all of them.
const (
	lessonWordGoal     = 5
	lessonDrillGoal    = 3
	lessonRolePlayGoal = 3
)

// catchUpWords turns the words step back to the series' earliest reached
// lesson with a word not yet met, once the current lesson has none. Steps
// stay as they are when the current lesson still has a word to meet, when
// every reached word is met, or when that lesson's volume has too few words
// up to it for a drill.
func catchUpWords(steps []lessonStepView, s course.Series, p progress.Words, day *learningDay) []lessonStepView {
	current := s.Current()
	for _, key := range current.Keys(current.Reached().Number, true, domain.CourseEntryKey) {
		if !p.Met(key) {
			return steps
		}
	}
	c, l, unmet, ok := s.FirstUnmet(domain.CourseEntryKey, p.Met)
	if !ok || len(c.Keys(l.Number, false, domain.CourseEntryKey)) < lessonMinWords {
		return steps
	}
	keys := c.Keys(l.Number, true, domain.CourseEntryKey)
	done := 0
	for _, key := range keys {
		if day.answered[domain.ItemVocab][key] {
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

// lessonPath lists today's steps for lesson of c, in the order a class takes
// them: the new words first, then grammar, sentences and word order, then a
// conversation. A step the lesson has too little for is left out, and so is
// role-play when it is unavailable. Review is the client's last step, since
// the due count is already on the page.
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
	add("words", domain.ItemVocab, c.Keys(lesson, true, domain.CourseEntryKey), lessonMinWords, lessonWordGoal)
	if _, vocab := h.drill(domain.ItemVocab); !vocab {
		var words []string
		for _, w := range c.Words(lesson, true) {
			words = append(words, w.ItemKey())
		}
		add("lessonWords", domain.ItemLessonWord, words, lessonMinWords, lessonWordGoal)
	}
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
