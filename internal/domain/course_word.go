package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemLessonWord tracks the lesson word drill, which asks for a course's own
// words in any study language, keyed by the word as the course spells it.
// The Japanese app drills its course words through the vocabulary drill
// instead, against the built-in word list.
const ItemLessonWord study.ItemKind = "lesson_word"

// LessonWordRecall is the lesson word drill's single direction: read the
// meaning and pick the word that says it.
const LessonWordRecall = "meaning_to_word"

// CourseWord is one word of a course's lesson with its reading and meaning.
type CourseWord struct {
	Text    string
	Reading string
	Meaning string
	Course  int64
	Lesson  int
}

// ItemKey returns the word's progress key.
func (w CourseWord) ItemKey() string {
	return w.Text
}

// Words returns the course's words that have a meaning for every lesson up
// to through, or that lesson alone when only is set, without repeats.
func (c Course) Words(through int, only bool) []CourseWord {
	seen := map[string]bool{}
	var out []CourseWord
	for _, l := range c.Lessons {
		if l.Number > through || (only && l.Number != through) {
			continue
		}
		for _, e := range l.Entries {
			text, meaning := strings.TrimSpace(e.Word), strings.TrimSpace(e.Meaning)
			if text == "" || meaning == "" || seen[text] {
				continue
			}
			seen[text] = true
			out = append(out, CourseWord{Text: text, Reading: strings.TrimSpace(e.Reading), Meaning: meaning, Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
