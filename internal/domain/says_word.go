package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// SaysWord reports whether line uses the vocabulary word key ("漢字\tかな"),
// written either way. A verb or adjective counts in an inflected form, such
// as 飲みました for 飲む, because its stem matches once the final kana is
// dropped. It is a display aid that can miss or over-match, so it never
// grades an answer or changes a schedule.
func SaysWord(line, key string) bool {
	spelling, reading, _ := strings.Cut(key, "\t")
	for _, form := range []string{spelling, reading} {
		if form != "" && (strings.Contains(line, form) || strings.Contains(line, inflectionStem(form))) {
			return true
		}
	}
	return false
}

// inflectionStem drops a final hiragana, keeping a form that would match too
// much on its own (a lone kana) whole.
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
