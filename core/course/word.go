package course

import "strings"

// Word is one word of a course's lesson with its reading and meaning.
type Word struct {
	Text    string
	Reading string
	Meaning string
	Course  int64
	Lesson  int
}

// ItemKey returns the word's progress key.
func (w Word) ItemKey() string {
	return w.Text
}

// Words returns the course's words that have a meaning for every lesson up
// to through, or that lesson alone when only is set, without repeats.
func (c Course) Words(through int, only bool) []Word {
	seen := map[string]bool{}
	var out []Word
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
			out = append(out, Word{Text: text, Reading: strings.TrimSpace(e.Reading), Meaning: meaning, Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
