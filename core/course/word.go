package course

import "strings"

type Word struct {
	Text    string
	Reading string
	Meaning string
	POS     string
	Course  int64
	Lesson  int
}

// WordForm is one way a sentence may write a word, such as "sent" for "send". Name tells the
// forms apart, such as "past", and is empty for the word as the course writes it.
type WordForm struct {
	Text string
	Name string
}

func (w Word) ItemKey() string {
	return w.Text
}

func WordKey(e Entry) string {
	if strings.TrimSpace(e.Meaning) == "" {
		return ""
	}
	return strings.TrimSpace(e.Word)
}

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
			out = append(out, Word{Text: key, Reading: strings.TrimSpace(e.Reading), Meaning: strings.TrimSpace(e.Meaning), POS: strings.TrimSpace(e.POS), Course: c.ID, Lesson: l.Number})
		}
	}
	return out
}
