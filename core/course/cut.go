package course

import (
	"slices"
	"strings"
	"unicode"
)

// CutSentence is a sentence in the pieces a learner puts back in order.
type CutSentence struct {
	Sentence
	Chunks []string
	// Joiner stands between two pieces: a space, or nothing in a language written without any.
	Joiner string
}

// Join puts pieces together as the sentence writes them.
func (s CutSentence) Join(chunks []string) string {
	return strings.Join(chunks, s.Joiner)
}

const (
	cutMinChunks = 3
	cutMaxChunks = 8
)

// WordCutter cuts the sentences of a language that puts spaces between its words. A phrase the
// course teaches stays in one piece.
type WordCutter struct {
	// Leading are the words that stay with the next one, such as articles, in lower case.
	Leading []string
}

// Cut lists the sentences of the lessons up to through, or of that lesson only, in 3 to 8 pieces.
// It leaves out shorter and longer ones, and examples of more than one sentence.
func (w WordCutter) Cut(c Course, through int, only bool) []CutSentence {
	phrases := coursePhrases(c)
	var out []CutSentence
	for _, s := range c.Sentences(through, only) {
		chunks := w.chunks(strings.Fields(s.Target), phrases)
		if len(chunks) < cutMinChunks || len(chunks) > cutMaxChunks || slices.ContainsFunc(chunks[:len(chunks)-1], endsSentence) {
			continue
		}
		if cut := (CutSentence{Sentence: s, Chunks: chunks, Joiner: " "}); cut.Join(chunks) == s.Target {
			out = append(out, cut)
		}
	}
	return out
}

func (w WordCutter) chunks(words []string, phrases [][]string) []string {
	var out []string
	for start := 0; start < len(words); {
		end := start
		for end < len(words)-1 && slices.Contains(w.Leading, strings.ToLower(words[end])) {
			end++
		}
		end += phraseLength(words[end:], phrases)
		out = append(out, strings.Join(words[start:end], " "))
		start = end
	}
	return out
}

func phraseLength(words []string, phrases [][]string) int {
	longest := 1
	for _, phrase := range phrases {
		if len(phrase) > longest && len(phrase) <= len(words) && startsWithPhrase(words, phrase) {
			longest = len(phrase)
		}
	}
	return longest
}

func startsWithPhrase(words, phrase []string) bool {
	last := len(phrase) - 1
	for i, want := range phrase {
		word := words[i]
		if i == last {
			word = strings.TrimRightFunc(word, unicode.IsPunct)
		}
		if !strings.EqualFold(word, want) {
			return false
		}
	}
	return true
}

func coursePhrases(c Course) [][]string {
	var out [][]string
	for _, l := range c.Lessons {
		for _, e := range l.Entries {
			if words := strings.Fields(e.Word); len(words) > 1 {
				out = append(out, words)
			}
		}
	}
	return out
}

func endsSentence(chunk string) bool {
	closed := strings.TrimRight(chunk, `"')’”`)
	return strings.HasSuffix(closed, ".") || strings.HasSuffix(closed, "?") || strings.HasSuffix(closed, "!")
}
