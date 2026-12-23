package domain

import (
	"slices"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// VocabIndex indexes a word catalog by spelling, kana reading, and item key
// for fast textbook matching and browse lookups. A nil *VocabIndex is safe to
// query and matches nothing.
type VocabIndex struct {
	words      []Word
	bySpelling map[string][]int
	byKana     map[string][]int
	byKey      map[string]int
}

// NewVocabIndex builds an immutable index over words.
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

// Find returns the word with ItemKey key.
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

// MatchCatalogWord finds the vocabulary entry a textbook word stands for. The
// written form decides first, narrowed by the reading when it has several
// readings (私: わたし, わたくし). A form the list spells differently (子ども
// for 子供) falls back to the reading, but only when that reading belongs to a
// single entry, so a homophone never borrows another word's progress.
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

// matchByMeaning settles a textbook word that MatchCatalogWord finds
// ambiguous: a kana-only あげます could be 上げる, 揚げる or 挙げる. Each
// candidate with the word's spelling or reading is scored by how many of the
// textbook gloss's Han characters its own gloss contains (給 for 上げる), and
// the word matches only when one candidate scores highest.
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

// sharesKanji reports whether a reading-only match is safe: every kanji in
// word appears in one of w's spellings, or the list writes w in kana. It keeps
// 子ども → 子供 and 鞄 → かばん but not 乗る → 載る or 韓国 → 勧告.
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

// foldKana maps katakana to hiragana so テレビ and てれび compare equal.
func foldKana(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'ァ' && r <= 'ヶ' {
			return r - 'ァ' + 'ぁ'
		}
		return r
	}, s)
}

// kanaOnly reports whether s is written in kana only.
func kanaOnly(s string) bool {
	for _, r := range s {
		if !isKana(r) {
			return false
		}
	}
	return s != ""
}

// BuildCourse turns a parsed file into a Course, matching every word against
// idx when idx is non-nil.
func (idx *VocabIndex) BuildCourse(in course.Import) course.Course {
	return course.Build(in, func(w course.FileWord) string {
		word, ok := idx.MatchCourseWord(w.Target, w.Reading, w.POS, w.Meaning)
		if !ok {
			return ""
		}
		return word.ItemKey()
	})
}
