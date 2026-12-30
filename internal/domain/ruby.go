package domain

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/language"
)

type RubySegment = language.RubySegment

func ParseRuby(s string) []RubySegment {
	runes := []rune(s)
	var segs []RubySegment
	textStart := 0

	for i := 0; i < len(runes); i++ {
		if runes[i] != '[' {
			continue
		}

		closeIdx := -1
		for j := i + 1; j < len(runes); j++ {
			if runes[j] == ']' {
				closeIdx = j
				break
			}
		}
		if closeIdx == -1 {
			break
		}

		wordStart := i
		for wordStart > textStart && runes[wordStart-1] != ' ' {
			wordStart--
		}

		if wordStart > textStart {
			spaceEnd := wordStart
			for spaceEnd > textStart && runes[spaceEnd-1] == ' ' {
				spaceEnd--
			}
			segs = append(segs, RubySegment{Text: string(runes[textStart:spaceEnd])})
		}

		segs = append(segs, RubySegment{
			Text:    string(runes[wordStart:i]),
			Reading: string(runes[i+1 : closeIdx]),
		})

		i = closeIdx
		textStart = closeIdx + 1
	}

	if textStart < len(runes) {
		segs = append(segs, RubySegment{Text: string(runes[textStart:])})
	}
	return segs
}

func PlainSegments(segs []RubySegment) string {
	var b strings.Builder
	for _, seg := range segs {
		b.WriteString(seg.Text)
	}
	return b.String()
}

func PlainRuby(s string) string {
	if !strings.ContainsRune(s, '[') {
		return s
	}
	return PlainSegments(ParseRuby(s))
}
