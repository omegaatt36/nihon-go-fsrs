package webapp

import "github.com/omegaatt36/nihon-go-fsrs/internal/domain"

// lessonStepView is one step of the day's path through a textbook lesson.
// Count is how many of the lesson's items of that kind were answered today,
// or the role-play lines sent today; the step is done once it reaches Goal.
type lessonStepView struct {
	// Kind is words, grammar, sentences, order or rolePlay.
	Kind  string
	Count int
	Goal  int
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

// lessonPath lists today's steps for lesson of c, in the order a class takes
// them: the new words first, then grammar, sentences and word order, then a
// conversation. A step the lesson has too little for is left out, and so is
// role-play when it is unavailable. Review is the client's last step, since
// the due count is already on the page.
func (h *Handler) lessonPath(c domain.Course, lesson int, day *learningDay, rolePlay bool) []lessonStepView {
	var steps []lessonStepView
	add := func(kind string, itemKind domain.ItemKind, keys []string, minimum, goal int) {
		if len(keys) < max(minimum, 1) {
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
	add("words", domain.ItemVocab, c.CourseKeys(lesson, true), lessonMinWords, lessonWordGoal)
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
