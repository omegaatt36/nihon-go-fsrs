package domain

import (
	"slices"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

type VocabIndex struct {
	words      []Word
	bySpelling map[string][]int
	byKana     map[string][]int
	byKey      map[string]int
}

func NewVocabIndex(words []Word) *VocabIndex {
	idx := &VocabIndex{
		words:      words,
		bySpelling: make(map[string][]int, len(words)),
		byKana:     make(map[string][]int, len(words)),
		byKey:      make(map[string]int, len(words)),
	}
	for i, w := range words {
		for _, s := range append([]string{w.Kanji}, w.Alts...) {
			if s != "" {
				idx.bySpelling[s] = append(idx.bySpelling[s], i)
			}
		}
		idx.byKana[foldKana(w.Kana)] = append(idx.byKana[foldKana(w.Kana)], i)
		key := w.ItemKey()
		if _, exists := idx.byKey[key]; !exists {
			idx.byKey[key] = i
		}
	}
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
	reading = foldKana(reading)
	written := word
	if written == "" {
		written = reading
	}
	if hits := idx.bySpelling[written]; len(hits) > 0 {
		if len(hits) == 1 {
			return idx.words[hits[0]], true
		}
		var narrowed []int
		for _, i := range hits {
			if reading != "" && foldKana(idx.words[i].Kana) == reading {
				narrowed = append(narrowed, i)
			}
		}
		if len(narrowed) == 1 {
			return idx.words[narrowed[0]], true
		}
		return Word{}, false
	}
	if reading == "" && kanaOnly(word) {
		reading = foldKana(word)
	}
	if reading == "" {
		return Word{}, false
	}
	if hits := idx.byKana[reading]; len(hits) == 1 && sharesKanji(word, idx.words[hits[0]]) {
		return idx.words[hits[0]], true
	}
	return Word{}, false
}

func (idx *VocabIndex) matchByMeaning(word, reading, meaning string) (Word, bool) {
	if idx == nil {
		return Word{}, false
	}
	reading = foldKana(reading)
	written := word
	if written == "" {
		written = reading
	}
	hits := idx.bySpelling[written]
	if len(hits) == 0 {
		if reading == "" && kanaOnly(word) {
			reading = foldKana(word)
		}
		for _, i := range idx.byKana[reading] {
			if sharesKanji(word, idx.words[i]) {
				hits = append(hits, i)
			}
		}
	}
	if len(hits) < 2 {
		return Word{}, false
	}
	var han []rune
	for _, r := range meaning {
		if isHan(r) && !slices.Contains(han, r) {
			han = append(han, r)
		}
	}
	best, bestScore, tied := -1, 0, false
	for _, i := range hits {
		_, gloss, _ := strings.Cut(idx.words[i].Simple, "]")
		score := 0
		for _, r := range han {
			if strings.ContainsRune(gloss, r) {
				score++
			}
		}
		switch {
		case score > bestScore:
			best, bestScore, tied = i, score, false
		case score == bestScore:
			tied = true
		}
	}
	if best < 0 || tied {
		return Word{}, false
	}
	return idx.words[best], true
}

func sharesKanji(word string, w Word) bool {
	spellings := append([]string{w.Kanji}, w.Alts...)
	if !strings.ContainsFunc(strings.Join(spellings, ""), isHan) {
		return true
	}
	for _, r := range word {
		if !isHan(r) {
			continue
		}
		found := false
		for _, s := range spellings {
			if strings.ContainsRune(s, r) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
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
