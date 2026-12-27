package editor

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

const (
	SeverityError   = "error"
	SeverityWarning = "warning"

	minDistractors    = 3
	minGrammarMatches = 2
)

// Diagnostic reports one validation issue on the course or grammar data.
type Diagnostic struct {
	Severity string
	Lesson   int
	Section  string
	Message  string
}

// OrderPreview captures the live word-order chunking result for one example.
type OrderPreview struct {
	Index  int
	JA     string
	ZH     string
	Chunks []string
	OK     bool
	Reason string
}

// GrammarMatchPreview shows how one grammar rule blanks an example sentence.
type GrammarMatchPreview struct {
	JA                string
	ZH                string
	Before            string
	Blank             string
	After             string
	Repeat            bool
	InOptions         bool
	Distractors       []string
	EnoughDistractors bool
}

// GrammarPointReport holds compilation status and example matches for one point.
type GrammarPointReport struct {
	PointIndex   int
	Key          string
	Lesson       int
	CompileError string
	Matches      []GrammarMatchPreview
	Issues       []string
}

// LessonReport summarizes counts, previews and diagnostics for one lesson.
type LessonReport struct {
	Lesson           int
	WordCount        int
	NonPureKanaCount int
	ExampleCount     int
	OrderPassed      int
	OrderTotal       int
	DialogueLines    int
	DialogueDistinct int
	DialogueSpeakers int
	GrammarCount     int
	OrderPreviews    []OrderPreview
	GrammarReports   []GrammarPointReport
	Diagnostics      []Diagnostic
}

// BookReport summarizes validation across the entire course and grammar file.
type BookReport struct {
	ParseError              string
	BookTitleMatchesGrammar bool
	Lessons                 map[int]LessonReport
	Diagnostics             []Diagnostic
	ErrorCount              int
	WarningCount            int
}

// Validate checks book and grammar with the same course, Japanese form,
// word-order chunking and grammar compilation rules the server uses.
func Validate(book course.File, grammar course.GrammarBookFile) BookReport {
	report := BookReport{
		BookTitleMatchesGrammar: true,
		Lessons:                 make(map[int]LessonReport, len(book.Lessons)),
	}
	addDiag := func(severity string, lesson int, section, format string, args ...any) {
		d := Diagnostic{
			Severity: severity,
			Lesson:   lesson,
			Section:  section,
			Message:  fmt.Sprintf(format, args...),
		}
		report.Diagnostics = append(report.Diagnostics, d)
		if severity == SeverityError {
			report.ErrorCount++
		} else {
			report.WarningCount++
		}
		if lesson > 0 {
			lr := report.Lessons[lesson]
			lr.Lesson = lesson
			lr.Diagnostics = append(lr.Diagnostics, d)
			report.Lessons[lesson] = lr
		}
	}

	if data, err := MarshalJSONPretty(book); err != nil {
		report.ParseError = err.Error()
		addDiag(SeverityError, 0, "course", "JSON encode failed: %v", err)
	} else if _, err := course.Parse(bytes.NewReader(data), jpcourse.LessonRules); err != nil {
		report.ParseError = err.Error()
		addDiag(SeverityError, 0, "course", "%v", err)
	}

	orderDict := jpcourse.FileOrderWords(book.Lessons)
	lessonsByNum := make(map[int]course.FileLesson, len(book.Lessons))
	seenLessonNums := map[int]bool{}

	for _, l := range book.Lessons {
		if seenLessonNums[l.Lesson] {
			addDiag(SeverityError, l.Lesson, "lesson", "duplicate lesson number %d", l.Lesson)
		}
		seenLessonNums[l.Lesson] = true
		lessonsByNum[l.Lesson] = l

		lr := report.Lessons[l.Lesson]
		lr.Lesson = l.Lesson

		checkDuplicateForms(l.Lesson, "verb_forms", l.VerbForms, addDiag)
		checkDuplicateForms(l.Lesson, "adjective_forms", l.AdjectiveForms, addDiag)

		seenWords := map[string]bool{}
		lr.WordCount = len(l.Words)
		for i, w := range l.Words {
			ja := strings.TrimSpace(w.Target)
			kana := strings.TrimSpace(w.Reading)
			zh := strings.TrimSpace(w.Meaning)
			pos := strings.TrimSpace(w.POS)
			if ja == "" && kana == "" {
				addDiag(SeverityError, l.Lesson, "words", "word #%d has neither ja nor kana", i+1)
			}
			if kana != "" && !jpcourse.IsPureKana(kana) {
				lr.NonPureKanaCount++
				addDiag(SeverityWarning, l.Lesson, "words", "word #%d (%s): kana %q is not pure kana", i+1, ja, kana)
			}
			if kana == "" {
				addDiag(SeverityWarning, l.Lesson, "words", "word #%d (%s): kana is empty", i+1, ja)
			}
			if zh == "" {
				addDiag(SeverityWarning, l.Lesson, "words", "word #%d (%s): zh is empty", i+1, ja)
			}
			if pos == "" {
				addDiag(SeverityWarning, l.Lesson, "words", "word #%d (%s): pos is empty", i+1, ja)
			}
			if wk := ja + "\x00" + kana; ja != "" || kana != "" {
				if seenWords[wk] {
					addDiag(SeverityWarning, l.Lesson, "words", "word #%d (%s / %s): duplicate word", i+1, ja, kana)
				}
				seenWords[wk] = true
			}
		}

		seenExJA := map[string]bool{}
		seenExZH := map[string]bool{}
		lr.ExampleCount = len(l.Examples)
		lr.OrderTotal = len(l.Examples)
		lr.OrderPreviews = make([]OrderPreview, 0, len(l.Examples))
		for i, ex := range l.Examples {
			ja := strings.TrimSpace(ex.Target)
			zh := strings.TrimSpace(ex.Meaning)
			if ja == "" {
				addDiag(SeverityError, l.Lesson, "examples", "example #%d has empty ja", i+1)
			}
			if zh == "" {
				addDiag(SeverityWarning, l.Lesson, "examples", "example #%d (%s): zh is empty", i+1, ja)
			}
			if ja != "" {
				if seenExJA[ja] {
					addDiag(SeverityWarning, l.Lesson, "examples", "example #%d: duplicate ja %q", i+1, ja)
				}
				seenExJA[ja] = true
			}
			if zh != "" {
				if seenExZH[zh] {
					addDiag(SeverityWarning, l.Lesson, "examples", "example #%d: duplicate zh %q", i+1, zh)
				}
				seenExZH[zh] = true
			}
			chunks, ok, reason := jpcourse.InspectOrderChunks(ja, orderDict)
			if ok {
				lr.OrderPassed++
			}
			lr.OrderPreviews = append(lr.OrderPreviews, OrderPreview{
				Index:  i,
				JA:     ja,
				ZH:     zh,
				Chunks: chunks,
				OK:     ok,
				Reason: reason,
			})
		}

		seenDlgJA := map[string]bool{}
		seenSpeakers := map[string]bool{}
		lr.DialogueLines = len(l.Dialogue)
		for i, d := range l.Dialogue {
			sp := strings.TrimSpace(d.Speaker)
			ja := strings.TrimSpace(d.Target)
			zh := strings.TrimSpace(d.Meaning)
			if ja == "" {
				addDiag(SeverityError, l.Lesson, "dialogue", "dialogue #%d has empty ja", i+1)
			} else {
				seenDlgJA[ja] = true
			}
			if sp != "" {
				seenSpeakers[sp] = true
			} else if len(l.Dialogue) > 0 {
				addDiag(SeverityWarning, l.Lesson, "dialogue", "dialogue #%d: speaker is empty", i+1)
			}
			if zh == "" && ja != "" {
				addDiag(SeverityWarning, l.Lesson, "dialogue", "dialogue #%d: zh is empty", i+1)
			}
		}
		lr.DialogueDistinct = len(seenDlgJA)
		lr.DialogueSpeakers = len(seenSpeakers)
		lr.Diagnostics = report.Lessons[l.Lesson].Diagnostics
		report.Lessons[l.Lesson] = lr
	}

	if len(grammar.Points) > 0 {
		if course.NormalizeBookTitle(grammar.Book) != course.NormalizeBookTitle(book.Book) {
			report.BookTitleMatchesGrammar = false
			addDiag(SeverityError, 0, "grammar", "grammar book %q does not match course book %q", grammar.Book, book.Book)
		}
	}

	seenKeys := map[string]bool{}
	for idx, def := range grammar.Points {
		key := strings.TrimSpace(def.Key)
		pr := GrammarPointReport{
			PointIndex: idx,
			Key:        key,
			Lesson:     def.Lesson,
		}
		if key != "" {
			if seenKeys[key] {
				msg := fmt.Sprintf("duplicate grammar key %q", key)
				pr.Issues = append(pr.Issues, msg)
				addDiag(SeverityError, def.Lesson, "grammar", "%s", msg)
			}
			seenKeys[key] = true
		}

		lesson, exists := lessonsByNum[def.Lesson]
		if !exists {
			msg := fmt.Sprintf("grammar %q references missing lesson %d", key, def.Lesson)
			pr.Issues = append(pr.Issues, msg)
			addDiag(SeverityError, def.Lesson, "grammar", "%s", msg)
		}

		p, err := course.NewGrammarPoint(def)
		if err != nil {
			pr.CompileError = err.Error()
			pr.Issues = append(pr.Issues, err.Error())
			addDiag(SeverityError, def.Lesson, "grammar", "%s", err.Error())
		} else if exists {
			seenJA := map[string]bool{}
			frames := map[string]bool{}
			matched := 0
			for _, ex := range lesson.Examples {
				ja := strings.TrimSpace(ex.Target)
				zh := strings.TrimSpace(ex.Meaning)
				if ja == "" || zh == "" || seenJA[ja] {
					continue
				}
				before, blank, after, ok := p.Blank(ja)
				if !ok {
					continue
				}
				seenJA[ja] = true
				frame := before + "\x00" + after + "\x00" + zh
				repeat := frames[frame]
				frames[frame] = true
				inOptions := slices.Contains(p.Options, blank)
				distractors := p.Distractors(blank)
				enough := len(distractors) >= minDistractors
				pr.Matches = append(pr.Matches, GrammarMatchPreview{
					JA:                ja,
					ZH:                zh,
					Before:            before,
					Blank:             blank,
					After:             after,
					Repeat:            repeat,
					InOptions:         inOptions,
					Distractors:       distractors,
					EnoughDistractors: enough,
				})
				if repeat {
					msg := fmt.Sprintf("grammar %q: repeat frame on %q", key, ja)
					pr.Issues = append(pr.Issues, msg)
					addDiag(SeverityWarning, def.Lesson, "grammar", "%s", msg)
					continue
				}
				matched++
				if !inOptions {
					msg := fmt.Sprintf("grammar %q: blank %q on %q not in options", key, blank, ja)
					pr.Issues = append(pr.Issues, msg)
					addDiag(SeverityError, def.Lesson, "grammar", "%s", msg)
				}
				if !enough {
					msg := fmt.Sprintf("grammar %q: blank %q has %d distractors (need >= %d)", key, blank, len(distractors), minDistractors)
					pr.Issues = append(pr.Issues, msg)
					addDiag(SeverityError, def.Lesson, "grammar", "%s", msg)
				}
			}
			if matched < minGrammarMatches {
				msg := fmt.Sprintf("grammar %q: %d non-repeat matches (recommended >= %d)", key, matched, minGrammarMatches)
				pr.Issues = append(pr.Issues, msg)
				addDiag(SeverityWarning, def.Lesson, "grammar", "%s", msg)
			}
		}

		lr := report.Lessons[def.Lesson]
		lr.Lesson = def.Lesson
		lr.GrammarCount++
		lr.GrammarReports = append(lr.GrammarReports, pr)
		report.Lessons[def.Lesson] = lr
	}

	return report
}

func checkDuplicateForms(lesson int, field string, forms []string, addDiag func(string, int, string, string, ...any)) {
	seen := map[string]bool{}
	for _, f := range forms {
		tf := strings.TrimSpace(f)
		if seen[tf] {
			addDiag(SeverityWarning, lesson, field, "duplicate form %q", tf)
		}
		seen[tf] = true
	}
}
