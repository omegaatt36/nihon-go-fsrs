package course

import "strings"

type Sentence struct {
	Target  string
	Meaning string
	Course  int64
	Lesson  int
	Wrong   string
}

func (s Sentence) ItemKey() string {
	return s.Target
}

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
