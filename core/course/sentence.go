package course

import "strings"

// Sentence is one textbook example sentence with its translation, and
// where it sits in the learner's course. A saved correction is one too, with
// Course 0.
type Sentence struct {
	Target  string
	Meaning string
	Course  int64
	Lesson  int
	// Wrong is a version the learner once said instead, offered as a wrong
	// option; empty for a textbook sentence.
	Wrong string
}

// ItemKey returns the sentence's progress key.
func (s Sentence) ItemKey() string {
	return s.Target
}

// Sentences returns the course's translated example sentences for every lesson
// up to through, or that lesson alone when only is set, without repeats.
func (c Course) Sentences(through int, only bool) []Sentence {
	seen := map[string]bool{}
	var out []Sentence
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
			out = append(out, Sentence{Target: target, Meaning: meaning, Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
