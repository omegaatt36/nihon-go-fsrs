package domain

import (
	"strings"
	"unicode"
)

const prolongedSoundMark = 'ー'

func isKana(r rune) bool {
	return r == prolongedSoundMark || unicode.In(r, unicode.Hiragana, unicode.Katakana)
}

func ContainsKanji(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han) {
			return true
		}
	}
	return false
}

type KanaAffixes struct {
	Prefix  string
	Stem    string
	Suffix  string
	Reading string
}

func (a KanaAffixes) StemIsKanjiOnly() bool {
	for _, r := range a.Stem {
		if !unicode.In(r, unicode.Han) {
			return false
		}
	}
	return a.Stem != ""
}

func SplitAffixes(kanji, kana string) (KanaAffixes, bool) {
	if !ContainsKanji(kanji) {
		return KanaAffixes{}, false
	}

	rs := []rune(kanji)
	start := 0
	for start < len(rs) && isKana(rs[start]) {
		start++
	}
	end := len(rs)
	for end > start && isKana(rs[end-1]) {
		end--
	}

	a := KanaAffixes{
		Prefix: string(rs[:start]),
		Stem:   string(rs[start:end]),
		Suffix: string(rs[end:]),
	}

	if !strings.HasPrefix(kana, a.Prefix) || !strings.HasSuffix(kana, a.Suffix) ||
		len(kana) <= len(a.Prefix)+len(a.Suffix) {
		return KanaAffixes{}, false
	}
	a.Reading = kana[len(a.Prefix) : len(kana)-len(a.Suffix)]

	return a, true
}

func (a KanaAffixes) SharesVisibleAffixes(other string) bool {
	return strings.HasPrefix(other, a.Prefix) && strings.HasSuffix(other, a.Suffix)
}
