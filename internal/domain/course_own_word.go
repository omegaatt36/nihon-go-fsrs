package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// OwnWord returns the drill word for an entry the word list has no match for,
// built from the textbook's own spelling, reading and meaning, so every word
// a learner imports can be drilled. ok is false for a matched entry and for
// one whose reading, after textbook notation is read, is not all kana.
func OwnWord(e course.Entry) (Word, bool) {
	if e.ItemKey != "" {
		return Word{}, false
	}
	pairs := courseSpellings(e.Word, e.Reading)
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

// CourseEntryKey is the progress key a Japanese entry drills under: the matched item's key, or
// its own word's. Empty when the entry cannot be drilled at all.
func CourseEntryKey(e course.Entry) string {
	if e.ItemKey != "" {
		return e.ItemKey
	}
	if w, ok := OwnWord(e); ok {
		return w.ItemKey()
	}
	return ""
}

// OwnWords returns the distinct own words of the courses' entries, in course
// and lesson order. The first entry wins when two share a key.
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
