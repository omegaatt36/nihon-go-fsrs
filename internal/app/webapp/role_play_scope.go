package webapp

import (
	"context"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	maxRolePlayKnownWords = 300
	maxRolePlayExamples   = 6
)

type rolePlayCourseView struct {
	ID          int64
	Title       string
	Lesson      int
	LessonTitle string
	Dialogue    bool
}

type rolePlayVocabulary struct {
	LessonWords    []string
	LessonExamples []string
	KnownWords     []string
	LessonDialogue []string `json:",omitempty"`
}

func (h *Handler) rolePlayCourses(ctx context.Context, userID int64) []rolePlayCourseView {
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return nil
	}
	var out []rolePlayCourseView
	for _, c := range courses {
		if len(c.Lessons) == 0 {
			continue
		}
		l := c.Reached()
		_, dialogue := roleplay.DialogueScenario(l.Dialogue)
		out = append(out, rolePlayCourseView{ID: c.ID, Title: c.Title, Lesson: l.Number, LessonTitle: l.Title, Dialogue: dialogue})
	}
	return out
}

func (h *Handler) rolePlayScope(ctx context.Context, userID, courseID int64) (rolePlayVocabulary, []course.Line, bool, error) {
	if h.courses == nil {
		return rolePlayVocabulary{}, nil, false, nil
	}
	c, found, err := h.courses.Course(ctx, userID, courseID)
	if err != nil || !found || len(c.Lessons) == 0 {
		return rolePlayVocabulary{}, nil, false, err
	}
	p, _ := h.loadWordProgress(ctx, userID)
	return courseVocabulary(c, p, h.words.Key), c.Reached().Dialogue, true, nil
}

func dialogueLines(lines []course.Line) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = l.Target
		if l.Speaker != "" {
			out[i] = l.Speaker + ": " + l.Target
		}
	}
	return out
}

func courseVocabulary(c course.Course, p progress.Words, keyOf course.EntryKey) rolePlayVocabulary {
	lesson := c.Reached()
	var v rolePlayVocabulary
	inLesson := map[string]bool{}
	for _, key := range c.Keys(lesson.Number, true, keyOf) {
		inLesson[key] = true
		v.LessonWords = append(v.LessonWords, domain.WordKeyLabel(key))
	}
	for _, e := range lesson.Examples {
		if len(v.LessonExamples) == maxRolePlayExamples {
			break
		}
		v.LessonExamples = append(v.LessonExamples, e.Target)
	}

	known := map[string]bool{}
	add := func(key string) {
		if inLesson[key] || known[key] || len(v.KnownWords) == maxRolePlayKnownWords {
			return
		}
		known[key] = true
		v.KnownWords = append(v.KnownWords, domain.WordKeyLabel(key))
	}
	for _, key := range c.Keys(lesson.Number, false, keyOf) {
		add(key)
	}
	var practised []string
	for key := range p.Introduced {
		practised = append(practised, key)
	}
	for key := range p.Learned {
		practised = append(practised, key)
	}
	for key, mark := range p.Marks {
		if mark == study.MarkKnown {
			practised = append(practised, key)
		}
	}
	slices.Sort(practised)
	for _, key := range practised {
		add(key)
	}
	return v
}
