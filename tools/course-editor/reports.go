package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func summary(v *editor.View) string {
	report := v.Report()
	if report.ErrorCount == 0 && report.WarningCount == 0 {
		return "OK (0 errors, 0 warnings)"
	}
	return fmt.Sprintf("%d error(s), %d warning(s)", report.ErrorCount, report.WarningCount)
}

func fileInfo(v *editor.View) string {
	return fmt.Sprintf("Course: %s%s | Grammar: %s%s",
		displayPath(v.CoursePath, "unsaved sample"), dirtyStar(v.DirtyCourse),
		displayPath(v.GrammarPath, "none"), dirtyStar(v.DirtyGrammar))
}

func bookOptions(v *editor.View) []fluidui.SelectOption {
	opts := make([]fluidui.SelectOption, 0, len(v.Folder.Books))
	for _, slot := range v.Folder.Books {
		opts = append(opts, fluidui.SelectOption{Value: slot.Key, Label: slot.Label})
	}
	return opts
}

func lessonRows(v *editor.View) []listRow {
	rows := make([]listRow, 0, len(v.Book.Lessons))
	for i, l := range v.Book.Lessons {
		lr := v.Report().Lessons[i]
		rows = append(rows, listRow{
			Key:   fmt.Sprintf("lesson-%d", i),
			Title: fmt.Sprintf("L%d: %s", l.Lesson, fallback(l.Title, "(untitled)")),
			Meta:  fmt.Sprintf("W:%d E:%d O:%d/%d D:%d G:%d", lr.WordCount, lr.ExampleCount, lr.OrderPassed, lr.OrderTotal, lr.DialogueLines, lr.GrammarCount),
			Index: i,
		})
	}
	return rows
}

func lessonSummary(v *editor.View) string {
	lr := v.LessonReport()
	if lr == nil {
		return "No lesson selected."
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "Words: %d (non-pure-kana: %d)\n", lr.WordCount, lr.NonPureKanaCount)
	fmt.Fprintf(&sb, "Examples: %d (OrderChunks passed: %d/%d)\n", lr.ExampleCount, lr.OrderPassed, lr.OrderTotal)
	fmt.Fprintf(&sb, "Dialogue: %d lines (%d distinct, %d speakers)\n", lr.DialogueLines, lr.DialogueDistinct, lr.DialogueSpeakers)
	fmt.Fprintf(&sb, "Grammar points: %d\n", lr.GrammarCount)
	if len(lr.Diagnostics) == 0 {
		sb.WriteString("\nNo diagnostics for this lesson.")
		return sb.String()
	}
	sb.WriteString("\nDiagnostics:\n")
	for _, d := range lr.Diagnostics {
		fmt.Fprintf(&sb, "- [%s] %s: %s\n", strings.ToUpper(d.Severity), d.Section, d.Message)
	}
	return sb.String()
}

func wordRows(v *editor.View) []listRow {
	l := v.Lesson()
	if l == nil {
		return nil
	}
	rows := make([]listRow, 0, len(l.Words))
	for i, w := range l.Words {
		flag := "OK"
		if strings.TrimSpace(w.Reading) == "" {
			flag = "NO-KANA"
		} else if !editor.KanaReading(w) {
			flag = "NON-KANA"
		}
		match := ""
		if v.Vocab != nil {
			match = " [OWN]"
			if vm := v.Vocab.Lookup(w); vm.Matched {
				match = " [" + strings.TrimSpace("PACK "+vm.Level) + "]"
			}
		}
		rows = append(rows, listRow{
			Key:   fmt.Sprintf("w-%d-%d", v.Selection.Lesson, i),
			Title: fmt.Sprintf("%s (%s)", fallback(w.Target, "?"), fallback(w.Reading, "—")),
			Meta:  fmt.Sprintf("%s · %s [%s]%s", fallback(w.Meaning, "—"), fallback(w.POS, "—"), flag, match),
			Index: i,
		})
	}
	return rows
}

func wordHint(v *editor.View) string {
	w := v.Word()
	if w == nil {
		return "Select or add a word."
	}
	kana := "empty"
	if strings.TrimSpace(w.Reading) != "" {
		kana = "INVALID: contains non-kana characters"
		if editor.KanaReading(*w) {
			kana = "pure kana OK"
		}
	}
	pack := "Data Pack: not loaded (pass --data-dir to check word matching)"
	if v.Vocab != nil {
		pack = "Data Pack: OWN word (no match in words.json)"
		if vm := v.Vocab.Lookup(*w); vm.Matched {
			audio := "no clip"
			if vm.HasAudio {
				audio = "has audio"
			}
			pack = fmt.Sprintf("Data Pack: MATCHED (%s / %s, %s, %s, %s)",
				vm.Kanji, vm.Kana, fallback(vm.Level, "no level"), fallback(vm.Simple, "no gloss"), audio)
		}
	}
	return fmt.Sprintf("ja: %s\nkana check: %s\nzh: %s\npos: %s\n%s",
		w.Target, kana, fallback(w.Meaning, "(empty)"), fallback(w.POS, "(empty)"), pack)
}

func exampleRows(v *editor.View) []listRow {
	l, lr := v.Lesson(), v.LessonReport()
	if l == nil {
		return nil
	}
	rows := make([]listRow, 0, len(l.Examples))
	for i, ex := range l.Examples {
		badge := "FAIL"
		if op := lr.OrderPreviews[i]; op.OK {
			badge = fmt.Sprintf("OK(%d)", len(op.Chunks))
		}
		rows = append(rows, listRow{
			Key:   fmt.Sprintf("e-%d-%d", v.Selection.Lesson, i),
			Title: fallback(ex.Target, "(empty sentence)"),
			Meta:  fmt.Sprintf("[%s] %s", badge, fallback(ex.Meaning, "—")),
			Index: i,
		})
	}
	return rows
}

func orderPreview(v *editor.View) string {
	if v.Example() == nil {
		return "Select or add an example sentence."
	}
	op := v.LessonReport().OrderPreviews[v.Selection.Example]
	if op.OK {
		return fmt.Sprintf("PASS (%d chunks):\n%s", len(op.Chunks), formatChunks(op.Chunks))
	}
	text := "SKIPPED: " + op.Reason
	if len(op.Chunks) > 0 {
		text += fmt.Sprintf("\nProduced (%d chunks): %s", len(op.Chunks), formatChunks(op.Chunks))
	}
	return text
}

func dialogueRows(v *editor.View) []listRow {
	l := v.Lesson()
	if l == nil {
		return nil
	}
	rows := make([]listRow, 0, len(l.Dialogue))
	for i, d := range l.Dialogue {
		rows = append(rows, listRow{
			Key:   fmt.Sprintf("d-%d-%d", v.Selection.Lesson, i),
			Title: fmt.Sprintf("#%d %s: %s", i+1, fallback(d.Speaker, "?"), fallback(d.Target, "(empty)")),
			Meta:  fallback(d.Meaning, "—"),
			Index: i,
		})
	}
	return rows
}

func dialogueSummary(v *editor.View) string {
	lr := v.LessonReport()
	if lr == nil {
		return "No dialogue lines."
	}
	return fmt.Sprintf("Lines: %d\nDistinct lines: %d (need >= 3 for 'What comes next?')\nSpeakers: %d",
		lr.DialogueLines, lr.DialogueDistinct, lr.DialogueSpeakers)
}

func grammarRows(v *editor.View) []listRow {
	l := v.Lesson()
	if l == nil {
		return nil
	}
	var rows []listRow
	for i, p := range v.Grammar.Points {
		pr := v.Report().Grammar[i]
		if p.Lesson != l.Lesson && !pr.NoLesson {
			continue
		}
		matches := fmt.Sprintf("matches: %d | issues: %d", len(pr.Matches), len(pr.Issues))
		if pr.CompileError != "" {
			matches = "COMPILE ERROR"
		}
		if pr.NoLesson {
			matches = fmt.Sprintf("lesson %d does not exist", p.Lesson)
		}
		rows = append(rows, listRow{
			Key:   fmt.Sprintf("g-%d", i),
			Title: fallback(p.Key, "(empty key)"),
			Meta:  fmt.Sprintf("%s | %s", fallback(p.Title, "(untitled)"), matches),
			Index: i,
		})
	}
	return rows
}

func grammarPreview(v *editor.View) string {
	if v.Point() == nil {
		return "Select or add a grammar point for this lesson."
	}
	return formatGrammarReport(v.Report().Grammar[v.Selection.Point])
}

func diagnosticRows(v *editor.View) []listRow {
	diagnostics := v.Report().Diagnostics
	rows := make([]listRow, 0, len(diagnostics))
	for i, d := range diagnostics {
		title := fmt.Sprintf("[%s] %s", strings.ToUpper(d.Severity), d.Section)
		if d.Lesson > 0 {
			title = fmt.Sprintf("[%s] L%02d %s", strings.ToUpper(d.Severity), d.Lesson, d.Section)
		}
		rows = append(rows, listRow{Key: fmt.Sprintf("diag-%d", i), Title: title, Meta: d.Message, Index: i})
	}
	return rows
}

func (s *studio) updateIMEReport() {
	single := s.imeSingle.Get()
	multi := s.imeMulti.Get()
	v := s.session.View()
	dict := editor.OrderWords(v.Book, v.Vocab)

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
