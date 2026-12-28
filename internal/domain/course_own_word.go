package domain

import (
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func OwnWord(e course.Entry) (Word, bool) {
	if e.ItemKey != "" {
		return Word{}, false
	}
	spelling, reading, ok := jpcourse.OwnWord(e.Word, e.Reading)
	if !ok {
		return Word{}, false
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
