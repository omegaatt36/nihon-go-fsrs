package domain

import (
	"strings"
	"unicode"
)

// prolongedSoundMark is 'ー'. Unicode gives it the Common script, not
// Katakana, so isKana must name it explicitly (ラーメン stays all-kana).
const prolongedSoundMark = 'ー'

func isKana(r rune) bool {
	return r == prolongedSoundMark || unicode.In(r, unicode.Hiragana, unicode.Katakana)
}

// ContainsKanji reports whether s contains at least one Han character.
func ContainsKanji(s string) bool {
	for _, r := range s {
		if unicode.In(r, unicode.Han) {
			return true
		}
	}
	return false
}

// KanaAffixes holds a word's kanji spelling split into the kana wrapping its kanji run, plus the run's reading.
// Prefix and Suffix are visible in the prompt, so quiz options must carry them too (see SharesVisibleAffixes).
type KanaAffixes struct {
	// Prefix is the leading kana run, typically an honorific ご/お.
	Prefix string
	// Stem is the middle between Prefix and Suffix, usually a pure Han run
	// (but see StemIsKanjiOnly).
	Stem string
	// Suffix is the trailing okurigana (送り仮名).
	Suffix string
	// Reading is Stem's reading, with both affixes peeled off.
	Reading string
}

// StemIsKanjiOnly reports whether Stem is a pure Han run. False for compounds
// like 申し込む, whose visible internal し must not be masked.
func (a KanaAffixes) StemIsKanjiOnly() bool {
	for _, r := range a.Stem {
		if !unicode.In(r, unicode.Han) {
			return false
		}
	}
	return a.Stem != ""
}

// SplitAffixes decomposes (kanji, kana) per KanaAffixes. ok is false when no
// kanji exists, the kana disagrees with the affixes, or nothing remains.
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

	// Not redundant with the HasPrefix/HasSuffix pair: a reading shorter
	// than its own affixes can match both ends by reusing the same rune.
	if !strings.HasPrefix(kana, a.Prefix) || !strings.HasSuffix(kana, a.Suffix) ||
		len(kana) <= len(a.Prefix)+len(a.Suffix) {
		return KanaAffixes{}, false
	}
	a.Reading = kana[len(a.Prefix) : len(kana)-len(a.Suffix)]

	return a, true
}

// SharesVisibleAffixes reports whether other carries a.Prefix and a.Suffix, so it works as a
// distractor for a prompt that exposes them. Words with neither affix accept any reading.
func (a KanaAffixes) SharesVisibleAffixes(other string) bool {
	return strings.HasPrefix(other, a.Prefix) && strings.HasSuffix(other, a.Suffix)
}
