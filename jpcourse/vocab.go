package jpcourse

import (
	"slices"
	"strings"
	"unicode"
)

type VocabEntry struct {
	Kanji, Kana, Simple string
	Alts                []string
	Level               string
}

// VocabIndex finds the vocabulary entry a word stands for. Methods return its index in
// the list given to NewVocabIndex, and a nil index matches nothing.
type VocabIndex struct {
	words              []VocabEntry
	bySpelling, byKana map[string][]int
}

func NewVocabIndex(words []VocabEntry) *VocabIndex {
	idx := &VocabIndex{
		words:      words,
		bySpelling: make(map[string][]int, len(words)),
		byKana:     make(map[string][]int, len(words)),
	}
	for i, w := range words {
		for _, s := range append([]string{w.Kanji}, w.Alts...) {
			if s != "" {
				idx.bySpelling[s] = append(idx.bySpelling[s], i)
			}
		}
		idx.byKana[foldKana(w.Kana)] = append(idx.byKana[foldKana(w.Kana)], i)
	}
	return idx
}

// MatchCatalogWord goes by the written form, then by a reading only one entry has. The
// entry must then share the word's kanji: 子ども finds 子供, but 乗る never takes the
// progress of its homophone 載る.
func (idx *VocabIndex) MatchCatalogWord(word, reading string) (int, bool) {
	if idx == nil {
		return 0, false
	}
	reading = foldKana(reading)
	written := word
	if written == "" {
		written = reading
	}
	if hits := idx.bySpelling[written]; len(hits) > 0 {
		if len(hits) == 1 {
			return hits[0], true
		}
		var narrowed []int
		for _, i := range hits {
			if reading != "" && foldKana(idx.words[i].Kana) == reading {
				narrowed = append(narrowed, i)
			}
		}
		if len(narrowed) == 1 {
			return narrowed[0], true
		}
		return 0, false
	}
	if reading == "" && kanaOnly(word) {
		reading = foldKana(word)
	}
	if reading == "" {
		return 0, false
	}
	if hits := idx.byKana[reading]; len(hits) == 1 && sharesKanji(word, idx.words[hits[0]]) {
		return hits[0], true
	}
	return 0, false
}

func (idx *VocabIndex) matchByMeaning(word, reading, meaning string) (int, bool) {
	if idx == nil {
		return 0, false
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
		return 0, false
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
		return 0, false
	}
	return best, true
}

func sharesKanji(word string, w VocabEntry) bool {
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
		if !isKanaRune(r) {
			return false
		}
	}
	return s != ""
}
