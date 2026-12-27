package domain

import (
	"slices"
	"strings"
	"unicode/utf8"
)

var onyomiRows = map[rune][]rune{
	'ア': []rune("アイウエオ"), 'カ': []rune("カキクケコ"), 'ガ': []rune("ガギグゲゴ"), 'サ': []rune("サシスセソ"), 'ザ': []rune("ザジズゼゾ"),
	'タ': []rune("タチツテト"), 'ダ': []rune("ダジズデド"), 'ナ': []rune("ナニヌネノ"), 'ハ': []rune("ハヒフヘホ"), 'バ': []rune("バビブベボ"),
	'マ': []rune("マミムメモ"), 'ヤ': []rune("ヤ　ユ　ヨ"), 'ラ': []rune("ラリルレロ"), 'ワ': []rune("ワ　　　　"),
}

var onyomiInUse = func() map[string]bool {
	used := make(map[string]bool)
	for _, k := range OnyomiKanjiTable {
		for _, on := range k.On {
			used[on] = true
		}
	}
	return used
}()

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

var onyomiSecondVowels = [...]string{"イ", "", "ウイ", "イ", "ウ"}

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
