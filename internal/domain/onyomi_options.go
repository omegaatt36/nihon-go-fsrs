package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// onyomiRows are the kana that can start an on'yomi, each row's vowels in the
// order a, i, u, e, o; "　" marks a kana that does not exist. ジ and ズ stand in
// for ヂ and ヅ, which are written that way.
var onyomiRows = map[rune][]rune{
	'ア': []rune("アイウエオ"), 'カ': []rune("カキクケコ"), 'ガ': []rune("ガギグゲゴ"), 'サ': []rune("サシスセソ"), 'ザ': []rune("ザジズゼゾ"),
	'タ': []rune("タチツテト"), 'ダ': []rune("ダジズデド"), 'ナ': []rune("ナニヌネノ"), 'ハ': []rune("ハヒフヘホ"), 'バ': []rune("バビブベボ"),
	'マ': []rune("マミムメモ"), 'ヤ': []rune("ヤ　ユ　ヨ"), 'ラ': []rune("ラリルレロ"), 'ワ': []rune("ワ　　　　"),
}

// onyomiInUse are the on'yomi some kanji of the table has. A wrong option is
// one of them where possible, so it cannot be ruled out as a sound no kanji has.
var onyomiInUse = func() map[string]bool {
	used := make(map[string]bool)
	for _, k := range OnyomiKanjiTable {
		for _, on := range k.On {
			used[on] = true
		}
	}
	return used
}()

// splitOnyomi cuts an on'yomi into the row and vowel of its first kana, the
// small kana after it, and its ending.
func splitOnyomi(on string) (row rune, vowel int, glide, ending string) {
	first, size := utf8.DecodeRuneInString(on)
	for r, kana := range onyomiRows {
		if i := slices.Index(kana, first); i >= 0 {
			row, vowel = r, i
			break
		}
	}
	rest := on[size:]
	if next, n := utf8.DecodeRuneInString(rest); strings.ContainsRune("ャュョ", next) && n > 0 {
		return row, vowel, rest[:n], rest[n:]
	}
	return row, vowel, "", rest
}

// onyomiShape is an on'yomi without its first consonant: テン and ケン are エン.
func onyomiShape(on string) string {
	_, vowel, glide, ending := splitOnyomi(on)
	return string(onyomiRows['ア'][vowel]) + glide + ending
}

func endsIn(endings string) func(OnyomiKanji, string) bool {
	return func(_ OnyomiKanji, on string) bool {
		_, _, _, ending := splitOnyomi(on)
		return ending != "" && strings.Contains(endings, ending)
	}
}

func startsIn(rows string) func(OnyomiKanji, string) bool {
	return func(_ OnyomiKanji, on string) bool {
		row, _, _, _ := splitOnyomi(on)
		return strings.ContainsRune(rows, row)
	}
}

// likelyFirst puts the readings some kanji has before those none has, after the
// first one, which is the mistake the rule guards against.
func likelyFirst(readings []string) []string {
	slices.SortStableFunc(readings[1:], func(a, b string) int {
		switch {
		case onyomiInUse[a] == onyomiInUse[b]:
			return 0
		case onyomiInUse[a]:
			return -1
		default:
			return 1
		}
	})
	return readings
}

// onyomiSecondVowels are the vowels an on'yomi can add to a syllable in a, i, u,
// e and o, in that order.
var onyomiSecondVowels = [...]string{"イ", "", "ウイ", "イ", "ウ"}

// otherEndings returns k's most common on'yomi with each of endings, and with
// none, in its place.
func otherEndings(endings string) func(OnyomiKanji) []string {
	return func(k OnyomiKanji) []string {
		_, vowel, glide, ending := splitOnyomi(k.On[0])
		if glide != "" {
			vowel = map[string]int{"ャ": 1, "ュ": 2, "ョ": 4}[glide]
		}
		stem := strings.TrimSuffix(k.On[0], ending)
		var out []string
		for _, e := range endings {
			if strings.ContainsRune("ウイ", e) && !strings.ContainsRune(onyomiSecondVowels[vowel], e) {
				continue
			}
			out = append(out, stem+string(e))
		}
		return likelyFirst(append(out, stem))
	}
}

// otherRows returns k's most common on'yomi moved to each of rows.
func otherRows(rows string) func(OnyomiKanji) []string {
	return func(k OnyomiKanji) []string {
		_, vowel, glide, ending := splitOnyomi(k.On[0])
		var out []string
		for _, row := range rows {
			out = append(out, string(onyomiRows[row][vowel])+glide+ending)
		}
		return likelyFirst(out)
	}
}

// otherVowelsBeforeN returns k's most common on'yomi with each vowel but its
// own, always before ン.
func otherVowelsBeforeN(k OnyomiKanji) []string {
	row, own, _, _ := splitOnyomi(k.On[0])
	var out []string
	for vowel, first := range onyomiRows[row] {
		if vowel != own {
			out = append(out, string(first)+"ン")
		}
	}
	return likelyFirst(out)
}
