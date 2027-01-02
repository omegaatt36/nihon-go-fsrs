package main

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

const wrappedLineRunes = 50

var (
	sentenceEnd   = regexp.MustCompile(`[.!?…]+["'”’)\]]*\s+`)
	abbreviations = regexp.MustCompile(`(?i)(?:^|[\s("“])(?:mr|mrs|ms|dr|prof|st|vs|approx|fig|[a-hj-z]|[a-z](?:\.[a-z])+)\.$`)
	lineEnd       = regexp.MustCompile(`[.!?:…]["'”’)\]]*$`)
	listItem      = regexp.MustCompile(`^(?:[-*•–]|\d+[.)])\s`)
)

func splitEnglish(text string) []string {
	var out []string
	for _, paragraph := range unwrapLines(text) {
		start := 0
		for _, end := range sentenceEnd.FindAllStringIndex(paragraph, -1) {
			head, rest := paragraph[start:end[1]], paragraph[end[1]:]
			if next, _ := utf8.DecodeRuneInString(rest); unicode.IsLower(next) || abbreviations.MatchString(strings.TrimSpace(head)) || listItem.MatchString(head) && len(strings.Fields(head)) == 1 {
				continue
			}
			out, start = append(out, strings.TrimSpace(head)), end[1]
		}
		if rest := strings.TrimSpace(paragraph[start:]); rest != "" {
			out = append(out, rest)
		}
	}
	return cutLong(out)
}

func unwrapLines(text string) []string {
	var out []string
	open := false
	for line := range strings.Lines(strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)) {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" {
			open = false
			continue
		}
		first, _ := utf8.DecodeRuneInString(line)
		if open && !listItem.MatchString(line) && (unicode.IsLower(first) || utf8.RuneCountInString(out[len(out)-1]) >= wrappedLineRunes) {
			out[len(out)-1] += " " + line
		} else {
			out = append(out, line)
		}
		open = !lineEnd.MatchString(line)
	}
	return out
}

func cutLong(sentences []string) []string {
	var out []string
	for _, s := range sentences {
		for utf8.RuneCountInString(s) > learner.OwnTextLineMaxRunes {
			head := string([]rune(s)[:learner.OwnTextLineMaxRunes])
			at := max(strings.LastIndex(head, ", "), strings.LastIndex(head, "; "))
			if at < len(head)/2 {
				at = strings.LastIndex(head, " ")
			}
			if at <= 0 {
				break
			}
			out, s = append(out, strings.TrimSpace(s[:at+1])), strings.TrimSpace(s[at+1:])
		}
		out = append(out, s)
	}
	return out
}
