package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type lessonStepView struct {
	Kind     string
	Count    int
	Goal     int
	Optional bool         `json:",omitempty"`
	CatchUp  *catchUpView `json:",omitempty"`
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

const lessonRolePlayGoal = 3

func (h *Handler) catchUpWords(steps []lessonStepView, s course.Series, p progress.Words, inPassed map[string]bool, day *learningDay) []lessonStepView {
	met := func(key string) bool { return p.Met(key) || inPassed[key] }
	hasWords := len(steps) > 0 && steps[0].Kind == "words"
	if hasWords && steps[0].Count < steps[0].Goal {
		return steps
	}
	current := s.Current()
	for _, key := range current.Keys(current.Reached().Number, true, h.words.Key) {
		if !met(key) {
			return steps
		}
	}
	c, l, unmet, ok := s.FirstUnmet(h.words.Key, met)
	if !ok || len(c.Keys(l.Number, false, h.words.Key)) < lessonMinWords {
		return steps
	}
	step, ok := day.wordStep(h.words.Kind, c.Keys(l.Number, true, h.words.Key), p)
	if !ok {
		return steps
	}
	_, volume := course.SeriesOf(c)
	step.CatchUp = &catchUpView{Course: c.ID, Lesson: l.Number, Volume: volume, Unmet: unmet}
	if hasWords {
		steps[0] = step
		return steps
	}
	return append([]lessonStepView{step}, steps...)
}

func (d *learningDay) answeredOf(kind study.ItemKind, keys []string) int {
	done := 0
	for _, key := range keys {
		if d.answered[kind][key] {
			done++
		}
	}
	return done
}

func (d *learningDay) wordStep(kind study.ItemKind, keys []string, p progress.Words) (lessonStepView, bool) {
	started, reserved, unmet := 0, 0, 0
	for _, key := range keys {
		_, today := d.newWords[key]
		_, ever := d.answeredWords[key]
		switch {
		case today && d.answered[kind][key]:
			started++
		case ever || p.IsLearned(key):
		case p.Met(key):
			reserved++
		default:
			unmet++
		}
	}
	goal := started + reserved + min(d.newLeft, unmet)
	return lessonStepView{Kind: "words", Count: started, Goal: goal}, goal > 0
}

func (h *Handler) lessonPath(ctx context.Context, userID int64, c course.Course, lesson int, p progress.Words, day *learningDay, passed, rolePlay bool) []lessonStepView {
	var steps []lessonStepView
	offers := func(kind study.ItemKind, keys []string, minimum int) bool {
		_, offered := h.drill(kind)
		if !offered || len(keys) < minimum {
			return false
		}
		if steps == nil {
			steps = []lessonStepView{}
		}
		return true
	}
	planned := func(name string, kind study.ItemKind, direction string, keys []string, goal int) {
		if passed {
			return
		}
		done := day.answeredOf(kind, keys)
		if done < goal {
			left, err := h.scheduler.PlannedLeft(ctx, userID, kind, direction, keys, day.now)
			if err != nil {
				slog.WarnContext(ctx, "failed to count what a lesson step can ask", "kind", kind, "error", err)
				left = goal
			}
			goal = min(goal, done+left)
		}
		if goal > 0 {
			steps = append(steps, lessonStepView{Kind: name, Count: done, Goal: goal})
		}
	}

	if keys := c.Keys(lesson, true, h.words.Key); offers(h.words.Kind, keys, lessonMinWords) {
		if step, ok := day.wordStep(h.words.Kind, keys, p); ok && !passed {
			steps = append(steps, step)
		}
	}
	for _, d := range h.lessonDrills {
		if part := d.Lesson; !part.Optional {
			if keys := part.Keys(c, lesson); offers(d.Kind, keys, 1) {
				planned(part.Step, d.Kind, part.Direction, keys, part.Goal)
			}
		}
	}
	var keys []string
	for _, s := range c.Sentences(lesson, true) {
		keys = append(keys, s.ItemKey())
	}
	if offers(drill.KindSentence, keys, lessonMinSentences) {
		planned("sentences", drill.KindSentence, drill.SentenceCompose, keys, drill.DailySentences)
	}
	for _, d := range h.lessonDrills {
		if part := d.Lesson; part.Optional {
			if keys := part.Keys(c, lesson); offers(d.Kind, keys, 1) {
				steps = append(steps, lessonStepView{Kind: part.Step, Count: day.answeredOf(d.Kind, keys), Goal: min(part.Goal, len(keys)), Optional: true})
			}
		}
	}
	if rolePlay {
		steps = append(steps, lessonStepView{Kind: "rolePlay", Count: day.rolePlayLines, Goal: lessonRolePlayGoal, Optional: true})
	}
	return steps
}
