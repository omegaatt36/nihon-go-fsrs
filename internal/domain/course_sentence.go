package domain

import "strings"

// ItemSentence tracks the textbook sentence drill, keyed by the sentence's
// Japanese text, so a sentence keeps its progress across re-imports.
const ItemSentence ItemKind = "sentence"

// SentenceCompose is the sentence drill's single direction: read the Chinese
// translation and pick the Japanese sentence that says it.
const SentenceCompose = "zh_ja"

// CourseSentence is one textbook example sentence with its translation, and
// where it sits in the learner's course. A saved correction is one too, with
// Course 0.
type CourseSentence struct {
	JA     string
	ZH     string
	Course int64
	Lesson int
	// Wrong is a version the learner once said instead, offered as a wrong
	// option; empty for a textbook sentence.
	Wrong string
}

// ItemKey returns the sentence's progress key.
func (s CourseSentence) ItemKey() string {
	return s.JA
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
			ja, zh := strings.TrimSpace(e.JA), strings.TrimSpace(e.ZH)
			if ja == "" || zh == "" || seen[ja] {
				continue
			}
			seen[ja] = true
			out = append(out, CourseSentence{JA: ja, ZH: zh, Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
