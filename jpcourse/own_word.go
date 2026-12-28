package jpcourse

import (
	"slices"
	"strings"
	"unicode"
)

// OwnWord reads a word the vocabulary list does not have. ok is false when it has no
// reading in kana, so the app cannot drill it.
func OwnWord(word, reading string) (written, kana string, ok bool) {
	pairs := CourseSpellings(word, reading)
	if len(pairs) == 0 {
		return "", "", false
	}
	written, kana = trimTilde(pairs[0][0]), trimTilde(pairs[0][1])
	if kana == "" && kanaOnly(written) {
		kana = written
	}
	if !kanaOnly(kana) {
		return "", "", false
	}
	if written == "" {
		written = kana
	}
	return written, kana, true
}

// SplitReading takes the kana around the kanji off both spelling and reading: 食べる with
// たべる gives stem 食, suffix べる and reading た.
func SplitReading(written, kana string) (prefix, stem, suffix, reading string, ok bool) {
	runes := []rune(written)
	if !slices.ContainsFunc(runes, isHan) {
		return "", "", "", "", false
	}
	start, end := 0, len(runes)
	for start < end && isKanaRune(runes[start]) {
		start++
	}
	for end > start && isKanaRune(runes[end-1]) {
		end--
	}
	prefix, stem, suffix = string(runes[:start]), string(runes[start:end]), string(runes[end:])
	if !strings.HasPrefix(kana, prefix) || !strings.HasSuffix(kana, suffix) || len(kana) <= len(prefix)+len(suffix) {
		return "", "", "", "", false
	}
	return prefix, stem, suffix, kana[len(prefix) : len(kana)-len(suffix)], true
}

func trimTilde(s string) string {
	return strings.TrimSpace(strings.Trim(s, "～〜~"))
}

func isKanaRune(r rune) bool {
	return r == 'ー' || unicode.In(r, unicode.Hiragana, unicode.Katakana)
}
