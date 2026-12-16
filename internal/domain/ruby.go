package domain

import "strings"

// RubySegment is one piece of a parsed example sentence: plain text (Reading
// empty) or a word paired with its furigana reading. See ParseRuby.
type RubySegment struct {
	Text    string
	Reading string
}

// ParseRuby parses "word[reading]" furigana pairs. A word runs from after
// the nearest preceding space, so delimiter spaces never survive into a segment.
func ParseRuby(s string) []RubySegment {
	runes := []rune(s)
	var segs []RubySegment
	textStart := 0 // start of the not-yet-emitted plain-text run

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
			// No matching "]": stop scanning. The trailing flush emits the
			// rest — this dangling "[" included — as plain text.
			break
		}

		// Walk back from "[" to the nearest preceding space (exclusive) or
		// textStart, whichever comes first.
		wordStart := i
		for wordStart > textStart && runes[wordStart-1] != ' ' {
			wordStart--
		}

		if wordStart > textStart {
			// Malformed input can repeat the delimiter space. Skip past the
			// whole run, so only the very last one leaks into Text.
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

// PlainSegments joins the surface text of parsed furigana segments.
func PlainSegments(segs []RubySegment) string {
	var b strings.Builder
	for _, seg := range segs {
		b.WriteString(seg.Text)
	}
	return b.String()
}

// PlainRuby strips word[reading] furigana annotations and delimiter spaces.
func PlainRuby(s string) string {
	if !strings.ContainsRune(s, '[') {
		return s
	}
	return PlainSegments(ParseRuby(s))
}
