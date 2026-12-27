package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func OwnWord(e course.Entry) (Word, bool) {
	if e.ItemKey != "" {
		return Word{}, false
	}
	pairs := jpcourse.CourseSpellings(e.Word, e.Reading)
	if len(pairs) == 0 {
		return Word{}, false
	}
	spelling, reading := trimTilde(pairs[0][0]), trimTilde(pairs[0][1])
	if reading == "" && isKanaText(spelling) {
		reading = spelling
	}
	if !isKanaText(reading) {
		return Word{}, false
	}
	if spelling == "" {
		spelling = reading
	}
	return Word{
		Kanji:   spelling,
		Kana:    reading,
		Romaji:  KanaToRomaji(reading),
		Simple:  e.Meaning,
		English: e.Meaning,
	}, true
}

func CourseEntryKey(e course.Entry) string {
	if e.ItemKey != "" {
		return e.ItemKey
	}
	if w, ok := OwnWord(e); ok {
		return w.ItemKey()
	}
	return ""
}

func OwnWords(courses []course.Course) []Word {
	seen := map[string]bool{}
	var out []Word
	for _, c := range courses {
		for _, l := range c.Lessons {
			for _, e := range l.Entries {
				w, ok := OwnWord(e)
				if !ok || seen[w.ItemKey()] {
					continue
				}
				seen[w.ItemKey()] = true
				out = append(out, w)
			}
		}
	}
	return MarkFalseFriends(out)
}

func trimTilde(s string) string {
	return strings.TrimSpace(strings.Trim(s, "～〜~"))
}

func isKanaText(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !isKana(r) {
			return false
		}
	}
	return true
}
