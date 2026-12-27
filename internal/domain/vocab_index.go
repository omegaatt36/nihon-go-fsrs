package domain

import (
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type VocabIndex struct {
	words   []Word
	matcher *jpcourse.VocabIndex
	byKey   map[string]int
}

func NewVocabIndex(words []Word) *VocabIndex {
	idx := &VocabIndex{
		words: words,
		byKey: make(map[string]int, len(words)),
	}
	entries := make([]jpcourse.VocabEntry, len(words))
	for i, w := range words {
		entries[i] = jpcourse.VocabEntry{Kanji: w.Kanji, Kana: w.Kana, Simple: w.Simple, Alts: w.Alts}
		key := w.ItemKey()
		if _, exists := idx.byKey[key]; !exists {
			idx.byKey[key] = i
		}
	}
	idx.matcher = jpcourse.NewVocabIndex(entries)
	return idx
}

func (idx *VocabIndex) Find(key string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	i, ok := idx.byKey[key]
	if !ok {
		return Word{}, false
	}
	return idx.words[i], true
}

func (idx *VocabIndex) MatchCatalogWord(word, reading string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	i, ok := idx.matcher.MatchCatalogWord(word, reading)
	if !ok {
		return Word{}, false
	}
	return idx.words[i], true
}

func (idx *VocabIndex) MatchCourseWord(word, reading, pos, meaning string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	i, ok := idx.matcher.MatchCourseWord(word, reading, pos, meaning)
	if !ok {
		return Word{}, false
	}
	return idx.words[i], true
}

func isHan(r rune) bool { return unicode.Is(unicode.Han, r) }

func foldKana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 'ァ' + 'ぁ'
		}
		return r
	}, s)
}

func kanaOnly(s string) bool {
	for _, r := range s {
		if !isKana(r) {
			return false
		}
	}
	return s != ""
}

func (idx *VocabIndex) BuildCourse(in course.Import) course.Course {
	return course.Build(in, func(w course.FileWord) string {
		word, ok := idx.MatchCourseWord(w.Target, w.Reading, w.POS, w.Meaning)
		if !ok {
			return ""
		}
		return word.ItemKey()
	})
}
