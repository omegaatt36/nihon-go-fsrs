package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ItemSentence tracks the textbook sentence drill, keyed by the sentence's
// Japanese text, so a sentence keeps its progress across re-imports.
const ItemSentence study.ItemKind = "sentence"

// Directions of the sentence drill.
const (
	// SentenceCompose shows the translation and asks for the sentence that
	// says it.
	SentenceCompose = "zh_ja"
	// SentenceListening plays the sentence and asks what it means. Only a
	// sentence learned in SentenceCompose starts in it, and a lesson counts as
	// understood by SentenceCompose alone, so starting to listen never undoes
	// a finished lesson.
	SentenceListening = "listening"
	// SentenceMixed asks for either of the two. It names a round, never a card.
	SentenceMixed = "mixed"
)

// CourseSentence is one textbook example sentence with its translation, and
// where it sits in the learner's course. A saved correction is one too, with
// Course 0.
type CourseSentence struct {
	Target  string
	Meaning string
	Course  int64
	Lesson  int
	// Wrong is a version the learner once said instead, offered as a wrong
	// option; empty for a textbook sentence.
	Wrong string
}

// ItemKey returns the sentence's progress key.
func (s CourseSentence) ItemKey() string {
	return s.Target
}

// Sentences returns the course's translated example sentences for every lesson
// up to through, or that lesson alone when only is set, without repeats.
func (c Course) Sentences(through int, only bool) []CourseSentence {
	seen := map[string]bool{}
	var out []CourseSentence
	for _, l := range c.Lessons {
		if l.Number > through || (only && l.Number != through) {
			continue
		}
		for _, e := range l.Examples {
			target, meaning := strings.TrimSpace(e.Target), strings.TrimSpace(e.Meaning)
			if target == "" || meaning == "" || seen[target] {
				continue
			}
			seen[target] = true
			out = append(out, CourseSentence{Target: target, Meaning: meaning, Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
