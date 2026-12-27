package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func SaysWord(line, key string) bool {
	spelling, reading, _ := strings.Cut(key, "\t")
	for _, form := range []string{spelling, reading} {
		if form != "" && (strings.Contains(line, form) || strings.Contains(line, inflectionStem(form))) {
			return true
		}
	}
	return false
}

func inflectionStem(form string) string {
	last, size := utf8.DecodeLastRuneInString(form)
	stem := form[:len(form)-size]
	if !unicode.Is(unicode.Hiragana, last) || stem == "" {
		return form
	}
	if hasKanji(stem) || utf8.RuneCountInString(stem) >= 2 {
		return stem
	}
	return form
}

func hasKanji(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}
