package editor

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type WordProblem string

const (
	WordEmpty      WordProblem = "empty"
	WordNotKana    WordProblem = "not kana"
	WordNoReading  WordProblem = "no reading"
	WordNoMeaning  WordProblem = "no meaning"
	WordNoPOS      WordProblem = "no part of speech"
	WordDuplicated WordProblem = "duplicate"
)

func wordProblems(w course.FileWord, seen map[string]bool) []WordProblem {
	ja, kana := strings.TrimSpace(w.Target), strings.TrimSpace(w.Reading)
	var problems []WordProblem
	if ja == "" && kana == "" {
		problems = append(problems, WordEmpty)
	} else if kana != "" && !KanaReading(w) {
		problems = append(problems, WordNotKana)
	} else if _, _, ok := jpcourse.OwnWord(ja, kana); !ok && kana == "" {
		problems = append(problems, WordNoReading)
	}
	if strings.TrimSpace(w.Meaning) == "" {
		problems = append(problems, WordNoMeaning)
	}
	if strings.TrimSpace(w.POS) == "" {
		problems = append(problems, WordNoPOS)
	}
	if key := ja + "\x00" + kana; ja != "" || kana != "" {
		if seen[key] {
			problems = append(problems, WordDuplicated)
		}
		seen[key] = true
	}
	return problems
}
