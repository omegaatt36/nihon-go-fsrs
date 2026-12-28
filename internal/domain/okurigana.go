package domain

import (
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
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
	prefix, stem, suffix, reading, ok := jpcourse.SplitReading(kanji, kana)
	return KanaAffixes{Prefix: prefix, Stem: stem, Suffix: suffix, Reading: reading}, ok
}

func (a KanaAffixes) SharesVisibleAffixes(other string) bool {
	return strings.HasPrefix(other, a.Prefix) && strings.HasSuffix(other, a.Suffix)
}
