package editor

import (
	"slices"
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

type WordDrill string

const (
	KanjiToReading   WordDrill = "kanji to reading"
	ReadingToMeaning WordDrill = "reading to meaning"
	MeaningToWord    WordDrill = "meaning to word"
	LessonWord       WordDrill = "lesson word"
)

type WordQuestion struct {
	Drill   WordDrill
	Prompt  string
	Answer  string
	Choices []string
}

type WordPreview struct {
	Match     VocabMatch
	Questions []WordQuestion
	Mismatch  bool
}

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

func (v *View) WordPreview() WordPreview {
	w := v.Word()
	if w == nil {
		return WordPreview{}
	}
	out := WordPreview{Match: v.Vocab.Lookup(*w)}
	written, kana, ok := jpcourse.OwnWord(w.Target, w.Reading)
	meaning := strings.TrimSpace(w.Meaning)
	if out.Match.Matched {
		written, kana, meaning, ok = out.Match.Kanji, out.Match.Kana, out.Match.Simple, true
		if written == "" {
			written = kana
		}
	}
	if ok {
		if _, _, _, _, reads := jpcourse.SplitReading(written, kana); reads {
			out.Questions = append(out.Questions, WordQuestion{Drill: KanjiToReading, Prompt: written, Answer: kana})
		} else {
			out.Mismatch = !jpcourse.IsPureKana(written)
		}
		out.Questions = append(out.Questions,
			WordQuestion{Drill: ReadingToMeaning, Prompt: kana, Answer: meaning},
			WordQuestion{Drill: MeaningToWord, Prompt: meaning, Answer: written})
	}
	if q, ok := v.lessonWordQuestion(*w); ok {
		out.Questions = append(out.Questions, q)
	}
	return out
}

func (v *View) lessonWordQuestion(w course.FileWord) (WordQuestion, bool) {
	const choices = 3
	text := course.WordKey(course.Entry{Word: w.Target, Meaning: w.Meaning})
	if text == "" {
		return WordQuestion{}, false
	}
	built := course.Build(course.Import{Lessons: v.Book.Lessons}, nil)
	words := built.Words(built.LastLesson(), false)
	number, meaning := v.Lesson().Lesson, strings.TrimSpace(w.Meaning)
	slices.SortStableFunc(words, func(a, b course.Word) int { return max(a.Lesson-number, 0) - max(b.Lesson-number, 0) })
	var others []string
	for _, other := range words {
		if strings.EqualFold(other.Text, text) || other.Meaning == meaning || slices.Contains(others, other.Text) {
			continue
		}
		if others = append(others, other.Text); len(others) == choices {
			return WordQuestion{Drill: LessonWord, Prompt: meaning, Answer: text, Choices: others}, true
		}
	}
	return WordQuestion{}, false
}
