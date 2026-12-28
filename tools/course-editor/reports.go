package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func (s *studio) refreshReports() {
	s.mu.Lock()
	snapshot := s.ws.Snapshot()
	book, grammar := snapshot.Book, snapshot.Grammar
	lIdx := s.activeLessonIdx
	wIdx := s.activeWordIdx
	eIdx := s.activeExampleIdx
	dIdx := s.activeDialogueIdx
	gIdx := s.activeGrammarIdx
	s.mu.Unlock()

	report := editor.Validate(book, grammar, s.vocab)
	if report.ErrorCount == 0 && report.WarningCount == 0 {
		s.summaryText.Set("OK (0 errors, 0 warnings)")
	} else {
		s.summaryText.Set(fmt.Sprintf("%d error(s), %d warning(s)", report.ErrorCount, report.WarningCount))
	}
	s.refreshFileStatus()

	lessonRows := make([]listRow, 0, len(book.Lessons))
	var selectedLessonRow listRow
	for i, l := range book.Lessons {
		lr := report.Lessons[i]
		row := listRow{
			Key:   fmt.Sprintf("lesson-%d", i),
			Title: fmt.Sprintf("L%d: %s", l.Lesson, fallback(l.Title, "(untitled)")),
			Meta:  fmt.Sprintf("W:%d E:%d O:%d/%d D:%d G:%d", lr.WordCount, lr.ExampleCount, lr.OrderPassed, lr.OrderTotal, lr.DialogueLines, lr.GrammarCount),
			Index: i,
		}
		lessonRows = append(lessonRows, row)
		if i == lIdx {
			selectedLessonRow = row
		}
	}
	s.lessonRows.Set(lessonRows)

	var wordRows, exampleRows, dialogueRows, grammarRows []listRow
	var selectedWordRow, selectedExampleRow, selectedDialogueRow, selectedGrammarRow listRow
	lessonSummary := "No lesson selected."
	wordHint := "Select or add a word."
	orderText := "Select or add an example sentence."
	dialogueSummary := "No dialogue lines."
	pointCanMove := false
	grammarText := "Select or add a grammar point for this lesson."

	if lIdx >= 0 && lIdx < len(book.Lessons) {
		l := book.Lessons[lIdx]
		lr := report.Lessons[lIdx]

		var sb strings.Builder
		fmt.Fprintf(&sb, "Words: %d (non-pure-kana: %d)\n", lr.WordCount, lr.NonPureKanaCount)
		fmt.Fprintf(&sb, "Examples: %d (OrderChunks passed: %d/%d)\n", lr.ExampleCount, lr.OrderPassed, lr.OrderTotal)
		fmt.Fprintf(&sb, "Dialogue: %d lines (%d distinct, %d speakers)\n", lr.DialogueLines, lr.DialogueDistinct, lr.DialogueSpeakers)
		fmt.Fprintf(&sb, "Grammar points: %d\n", lr.GrammarCount)
		if len(lr.Diagnostics) == 0 {
			sb.WriteString("\nNo diagnostics for this lesson.")
		} else {
			sb.WriteString("\nDiagnostics:\n")
			for _, d := range lr.Diagnostics {
				fmt.Fprintf(&sb, "- [%s] %s: %s\n", strings.ToUpper(d.Severity), d.Section, d.Message)
			}
		}
		lessonSummary = sb.String()

		for i, w := range l.Words {
			flag := "OK"
			if w.Reading != "" && !jpcourse.IsPureKana(strings.TrimSpace(w.Reading)) {
				flag = "NON-KANA"
			} else if strings.TrimSpace(w.Reading) == "" {
				flag = "NO-KANA"
			}
			matchTag := ""
			if s.vocab != nil {
				vm := s.vocab.Lookup(w)
				if vm.Matched {
					if vm.Level != "" {
						matchTag = fmt.Sprintf(" [PACK %s]", vm.Level)
					} else {
						matchTag = " [PACK]"
					}
				} else {
					matchTag = " [OWN]"
				}
			}
			row := listRow{
				Key:   fmt.Sprintf("w-%d-%d", lIdx, i),
				Title: fmt.Sprintf("%s (%s)", fallback(w.Target, "?"), fallback(w.Reading, "—")),
				Meta:  fmt.Sprintf("%s · %s [%s]%s", fallback(w.Meaning, "—"), fallback(w.POS, "—"), flag, matchTag),
				Index: i,
			}
			wordRows = append(wordRows, row)
			if i == wIdx {
				selectedWordRow = row
				kanaStatus := "empty"
				if k := strings.TrimSpace(w.Reading); k != "" {
					if jpcourse.IsPureKana(k) {
						kanaStatus = "pure kana OK"
					} else {
						kanaStatus = "INVALID: contains non-kana characters"
					}
				}
				vocabLine := "Data Pack: not loaded (pass --data-dir to check word matching)"
				if s.vocab != nil {
					vm := s.vocab.Lookup(w)
					if vm.Matched {
						audioTag := "no clip"
						if vm.HasAudio {
							audioTag = "has audio"
						}
						vocabLine = fmt.Sprintf("Data Pack: MATCHED (%s / %s, %s, %s, %s)",
							vm.Kanji, vm.Kana, fallback(vm.Level, "no level"), fallback(vm.Simple, "no gloss"), audioTag)
					} else {
						vocabLine = "Data Pack: OWN word (no match in words.json)"
					}
				}
				wordHint = fmt.Sprintf("ja: %s\nkana check: %s\nzh: %s\npos: %s\n%s",
					w.Target, kanaStatus, fallback(w.Meaning, "(empty)"), fallback(w.POS, "(empty)"), vocabLine)
			}
		}

		for i, ex := range l.Examples {
			badge := "FAIL"
			if i < len(lr.OrderPreviews) && lr.OrderPreviews[i].OK {
				badge = fmt.Sprintf("OK(%d)", len(lr.OrderPreviews[i].Chunks))
			}
			row := listRow{
				Key:   fmt.Sprintf("e-%d-%d", lIdx, i),
				Title: fallback(ex.Target, "(empty sentence)"),
				Meta:  fmt.Sprintf("[%s] %s", badge, fallback(ex.Meaning, "—")),
				Index: i,
			}
			exampleRows = append(exampleRows, row)
			if i == eIdx && i < len(lr.OrderPreviews) {
				selectedExampleRow = row
				op := lr.OrderPreviews[i]
				if op.OK {
					orderText = fmt.Sprintf("PASS (%d chunks):\n%s", len(op.Chunks), formatChunks(op.Chunks))
				} else {
					var b strings.Builder
					fmt.Fprintf(&b, "SKIPPED: %s", op.Reason)
					if len(op.Chunks) > 0 {
						fmt.Fprintf(&b, "\nProduced (%d chunks): %s", len(op.Chunks), formatChunks(op.Chunks))
					}
					orderText = b.String()
				}
			}
		}

		for i, d := range l.Dialogue {
			row := listRow{
				Key:   fmt.Sprintf("d-%d-%d", lIdx, i),
				Title: fmt.Sprintf("#%d %s: %s", i+1, fallback(d.Speaker, "?"), fallback(d.Target, "(empty)")),
				Meta:  fallback(d.Meaning, "—"),
				Index: i,
			}
			dialogueRows = append(dialogueRows, row)
			if i == dIdx {
				selectedDialogueRow = row
			}
		}
		dialogueSummary = fmt.Sprintf("Lines: %d\nDistinct lines: %d (need >= 3 for 'What comes next?')\nSpeakers: %d",
			lr.DialogueLines, lr.DialogueDistinct, lr.DialogueSpeakers)

		for idx, p := range grammar.Points {
			pr := report.Grammar[idx]
			if p.Lesson != l.Lesson && !pr.NoLesson {
				continue
			}
			matchSummary := fmt.Sprintf("matches: %d | issues: %d", len(pr.Matches), len(pr.Issues))
			if pr.CompileError != "" {
				matchSummary = "COMPILE ERROR"
			}
			if pr.NoLesson {
				matchSummary = fmt.Sprintf("lesson %d does not exist", p.Lesson)
			}
			row := listRow{
				Key:   fmt.Sprintf("g-%d", idx),
				Title: fallback(p.Key, "(empty key)"),
				Meta:  fmt.Sprintf("%s | %s", fallback(p.Title, "(untitled)"), matchSummary),
				Index: idx,
			}
			grammarRows = append(grammarRows, row)
			if idx == gIdx {
				selectedGrammarRow = row
				grammarText = formatGrammarReport(pr)
				pointCanMove = pr.NoLesson
			}
		}
	}

	s.wordRows.Set(wordRows)
	s.exampleRows.Set(exampleRows)
	s.dialogueRows.Set(dialogueRows)
	s.grammarRows.Set(grammarRows)

	diagRows := make([]listRow, 0, len(report.Diagnostics))
	for i, d := range report.Diagnostics {
		title := fmt.Sprintf("[%s] %s", strings.ToUpper(d.Severity), d.Section)
		if d.Lesson > 0 {
			title = fmt.Sprintf("[%s] L%02d %s", strings.ToUpper(d.Severity), d.Lesson, d.Section)
		}
		diagRows = append(diagRows, listRow{
			Key:   fmt.Sprintf("diag-%d", i),
			Title: title,
			Meta:  d.Message,
			Index: i,
		})
	}
	s.diagRows.Set(diagRows)

	s.setLoading(true)
	if selectedLessonRow.Key != "" {
		s.lessonSelect.Set(selectedLessonRow)
	}
	if selectedWordRow.Key != "" {
		s.wordSelect.Set(selectedWordRow)
	}
	if selectedExampleRow.Key != "" {
		s.exampleSelect.Set(selectedExampleRow)
	}
	if selectedDialogueRow.Key != "" {
		s.dialogueSelect.Set(selectedDialogueRow)
	}
	s.grammarSelect.Set(selectedGrammarRow)
	s.setLoading(false)

	s.hasLesson.Set(selectedLessonRow.Key != "")
	s.hasWord.Set(selectedWordRow.Key != "")
	s.hasExample.Set(selectedExampleRow.Key != "")
	s.hasDialogue.Set(selectedDialogueRow.Key != "")
	s.hasPoint.Set(selectedGrammarRow.Key != "")

	s.lessonSummary.Set(lessonSummary)
	s.wordHint.Set(wordHint)
	s.orderPreview.Set(orderText)
	s.dialogueSummary.Set(dialogueSummary)
	s.grammarPreview.Set(grammarText)
	s.pointCanMove.Set(pointCanMove)
}

func (s *studio) updateIMEReport() {
	single := s.imeSingle.Get()
	multi := s.imeMulti.Get()
	s.mu.Lock()
	dict := editor.OrderWords(s.ws.Book, s.vocab)
	s.mu.Unlock()

	chunks, ok, reason := jpcourse.InspectOrderChunks(single, dict)
	orderLine := "empty"
	if strings.TrimSpace(single) != "" {
		if ok {
			orderLine = fmt.Sprintf("PASS (%d): %s", len(chunks), formatChunks(chunks))
		} else {
			orderLine = fmt.Sprintf("SKIP: %s", reason)
			if len(chunks) > 0 {
				orderLine += " | " + formatChunks(chunks)
			}
		}
	}
	s.imeReport.Set(fmt.Sprintf("Single-line: %d runes | %d bytes | IsPureKana=%v | OrderChunks: %s\nMulti-line: %d runes | %d bytes | %d lines",
		utf8.RuneCountInString(single), len(single), jpcourse.IsPureKana(strings.TrimSpace(single)), orderLine,
		utf8.RuneCountInString(multi), len(multi), strings.Count(multi, "\n")+1))
}

func formatGrammarReport(pr editor.GrammarPointReport) string {
	var sb strings.Builder
	if pr.CompileError != "" {
		fmt.Fprintf(&sb, "COMPILE ERROR: %s\n", pr.CompileError)
		return sb.String()
	}
	fmt.Fprintf(&sb, "Key: %s (Lesson %d) — %d matched example(s)\n", fallback(pr.Key, "(empty)"), pr.Lesson, len(pr.Matches))
	for _, m := range pr.Matches {
		flags := make([]string, 0, 3)
		if m.Repeat {
			flags = append(flags, "REPEAT")
		}
		if !m.InOptions {
			flags = append(flags, "NOT-IN-OPTIONS")
		}
		if !m.EnoughDistractors {
			flags = append(flags, fmt.Sprintf("DISTRACTORS:%d<3", len(m.Distractors)))
		}
		tag := "OK"
		if len(flags) > 0 {
			tag = strings.Join(flags, ",")
		}
		fmt.Fprintf(&sb, "- [%s] %s[___]%s  ans=%q  distractors=%d\n", tag, m.Before, m.After, m.Blank, len(m.Distractors))
	}
	if len(pr.Issues) > 0 {
		sb.WriteString("\nIssues:\n")
		for _, issue := range pr.Issues {
			fmt.Fprintf(&sb, "- %s\n", issue)
		}
	}
	return sb.String()
}

func formatChunks(chunks []string) string {
	parts := make([]string, len(chunks))
	for i, c := range chunks {
		parts[i] = "[" + c + "]"
	}
	return strings.Join(parts, " ")
}

func splitLines(s string) []string {
	raw := strings.Split(s, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func formatAlikeGroups(groups [][]string) string {
	lines := make([]string, 0, len(groups))
	for _, g := range groups {
		lines = append(lines, strings.Join(g, ", "))
	}
	return strings.Join(lines, "\n")
}

func parseAlikeGroups(s string) [][]string {
	var groups [][]string
	for _, line := range splitLines(s) {
		var grp []string
		for _, item := range strings.Split(line, ",") {
			if t := strings.TrimSpace(item); t != "" {
				grp = append(grp, t)
			}
		}
		if len(grp) > 0 {
			groups = append(groups, grp)
		}
	}
	return groups
}

func contains(list []string, target string) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func fallback(s, alt string) string {
	if strings.TrimSpace(s) == "" {
		return alt
	}
	return s
}

func displayPath(p, empty string) string {
	if p == "" {
		return empty
	}
	return filepath.Base(p)
}

func dirtyStar(dirty bool) string {
	if dirty {
		return "*"
	}
	return ""
}
