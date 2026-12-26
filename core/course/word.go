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

// WordKey is the EntryKey of an app that drills a course's words as the course
// writes them, without matching them to a word list. An entry with no text or
// no meaning cannot be asked.
func WordKey(e Entry) string {
	if strings.TrimSpace(e.Meaning) == "" {
		return ""
	}
	return strings.TrimSpace(e.Word)
}

// Words returns the course's words that WordKey can key for every lesson up
// to through, or that lesson alone when only is set, without repeats.
func (c Course) Words(through int, only bool) []Word {
	seen := map[string]bool{}
	var out []Word
	for _, l := range c.Lessons {
		if l.Number > through || (only && l.Number != through) {
			continue
		}
		for _, e := range l.Entries {
			key := WordKey(e)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Word{Text: key, Reading: strings.TrimSpace(e.Reading), Meaning: strings.TrimSpace(e.Meaning), Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
