package webapp

import (
	"context"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

const (
	// maxRolePlayKnownWords caps the known words sent with each turn.
	maxRolePlayKnownWords = 300
	// maxRolePlayExamples caps the lesson sentences that show its grammar.
	maxRolePlayExamples = 6
)

// rolePlayCourseView is a textbook a scene can keep to, at the lesson the
// learner reached.
type rolePlayCourseView struct {
	ID          int64
	Title       string
	Lesson      int
	LessonTitle string
	// Dialogue is true when the reached lesson has a dialogue to replay.
	Dialogue bool
}

// rolePlayVocabulary is what a scene keeps to: the reached lesson's words and
// sentences, and the words the learner already met, learned or marked known,
// with the textbook's earlier lessons. Words read "漢字(かな)", or kana alone.
type rolePlayVocabulary struct {
	LessonWords    []string
	LessonExamples []string
	KnownWords     []string
	// LessonDialogue is the reached lesson's dialogue, one "speaker: line"
	// each, sent only for the scene that replays it.
	LessonDialogue []string `json:",omitempty"`
}

// rolePlayCourses lists the learner's textbooks with a lesson to keep to.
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
		_, dialogue := domain.DialogueScenario(l.Dialogue)
		out = append(out, rolePlayCourseView{ID: c.ID, Title: c.Title, Lesson: l.Number, LessonTitle: l.Title, Dialogue: dialogue})
	}
	return out
}

// rolePlayScope builds the vocabulary for courseID and returns the reached
// lesson's dialogue; found is false when the learner has no such course with
// lessons.
func (h *Handler) rolePlayScope(ctx context.Context, userID, courseID int64) (rolePlayVocabulary, []course.Line, bool, error) {
	if h.courses == nil {
		return rolePlayVocabulary{}, nil, false, nil
	}
	c, found, err := h.courses.Course(ctx, userID, courseID)
	if err != nil || !found || len(c.Lessons) == 0 {
		return rolePlayVocabulary{}, nil, false, err
	}
	p, _ := h.loadWordProgress(ctx, userID)
	return courseVocabulary(c, p), c.Reached().Dialogue, true, nil
}

// dialogueLines writes a dialogue for the model, one "speaker: line" each,
// or the line alone when the book names no speaker.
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

func courseVocabulary(c course.Course, p progress.Words) rolePlayVocabulary {
	lesson := c.Reached()
	var v rolePlayVocabulary
	inLesson := map[string]bool{}
	for _, key := range c.Keys(lesson.Number, true, domain.CourseEntryKey) {
		inLesson[key] = true
		v.LessonWords = append(v.LessonWords, keyLabel(key))
	}
	for _, e := range lesson.Examples {
		if len(v.LessonExamples) == maxRolePlayExamples {
			break
		}
		v.LessonExamples = append(v.LessonExamples, e.Target)
	}

	// Earlier lessons come first, then the rest of what the learner knows.
	known := map[string]bool{}
	add := func(key string) {
		if inLesson[key] || known[key] || len(v.KnownWords) == maxRolePlayKnownWords {
			return
		}
		known[key] = true
		v.KnownWords = append(v.KnownWords, keyLabel(key))
	}
	for _, key := range c.Keys(lesson.Number, false, domain.CourseEntryKey) {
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
		if mark == domain.MarkKnown {
			practised = append(practised, key)
		}
	}
	slices.Sort(practised)
	for _, key := range practised {
		add(key)
	}
	return v
}

// keyLabel writes a vocabulary key as 漢字(かな), or the kana alone.
func keyLabel(key string) string {
	spelling, reading, _ := strings.Cut(key, "\t")
	if reading == "" || reading == spelling {
		return spelling
	}
	return spelling + "(" + reading + ")"
}
