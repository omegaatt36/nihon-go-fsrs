package main

import (
	"fmt"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

type wordColumn struct {
	field string
	title string
	grow  float64
	of    func(*course.FileWord) *string
}

var wordColumns = []wordColumn{
	{"ja", "漢字", 3, func(w *course.FileWord) *string { return &w.Target }},
	{"kana", "假名", 3, func(w *course.FileWord) *string { return &w.Reading }},
	{"zh", "中文", 4, func(w *course.FileWord) *string { return &w.Meaning }},
	{"pos", "詞性", 2.5, func(w *course.FileWord) *string { return &w.POS }},
}

var wordProblemTexts = map[editor.WordProblem]struct {
	text   string
	column int
}{
	editor.WordEmpty:      {"沒有漢字和假名", 0},
	editor.WordNotKana:    {"假名欄有別的字", 1},
	editor.WordNoReading:  {"缺假名", 1},
	editor.WordNoMeaning:  {"缺中文", 2},
	editor.WordNoPOS:      {"缺詞性", 3},
	editor.WordDuplicated: {"跟前面重複", 0},
}

var wordDrillTexts = map[editor.WordDrill]string{
	editor.KanjiToReading:   "單字：漢字 → 讀音",
	editor.ReadingToMeaning: "單字：讀音 → 意思",
	editor.MeaningToWord:    "單字：意思 → 漢字",
	editor.LessonWord:       "課本單字：選出意思相同的單字",
}

const (
	statusWidth = 104
	deleteWidth = 36
	focusTries  = 5
	wordListID  = "words"
)

type wordRow struct {
	Key   string
	Index int
	Blank bool
}

type wordIssue struct {
	Key    string
	Text   string
	Row    int
	Column int
}

type wordTable struct {
	s         *studio
	composing bool
	target    string
}

func columnOf(change editor.Change) int {
	if change.Area == editor.AreaWords {
		for i, c := range wordColumns {
			if c.field == change.Field {
				return i
			}
		}
	}
	return -1
}

func wordRows(v *editor.View) []wordRow {
	l := v.Lesson()
	if l == nil {
		return nil
	}
	rows := make([]wordRow, len(l.Words)+1)
	for i := range rows {
		rows[i] = wordRow{Key: fmt.Sprintf("w-%d-%d-%d", v.Opened, v.Selection.Lesson, i), Index: i, Blank: i == len(l.Words)}
	}
	return rows
}

func (t *wordTable) cell(row, column int) *ref[string] {
	c := wordColumns[column]
	return &ref[string]{
		session: t.s.session,
		get: func(v *editor.View) string {
			if w := v.WordAt(row); w != nil {
				return *c.of(w)
			}
			return ""
		},
		set: func(text string) {
			t.s.session.EditWord(row, c.field, func(w *course.FileWord) { *c.of(w) = text })
		},
	}
}

func (t *wordTable) selected() *ref[wordRow] {
	return &ref[wordRow]{
		session: t.s.session,
		get: func(v *editor.View) wordRow {
			if rows := wordRows(v); v.Selection.Word < len(rows) {
				return rows[v.Selection.Word]
			}
			return wordRow{}
		},
		set: func(r wordRow) {
			if r.Key != "" {
				t.s.session.SelectWord(r.Index)
			}
		},
	}
}

func wordProblem(v *editor.View, row int) string {
	lr := v.LessonReport()
	if lr == nil || row >= len(lr.WordProblems) {
		return ""
	}
	texts := make([]string, len(lr.WordProblems[row]))
	for i, problem := range lr.WordProblems[row] {
		texts[i] = wordProblemTexts[problem].text
	}
	return strings.Join(texts, "、")
}

func wordSource(v *editor.View, row int) string {
	w := v.WordAt(row)
	if w == nil || wordProblem(v, row) != "" {
		return ""
	}
	if v.Vocab == nil {
		return "可以出題"
	}
	if match := v.Vocab.Lookup(*w); match.Matched {
		return strings.TrimSpace("字庫 " + match.Level)
	}
	return "自訂"
}

func wordIssues(v *editor.View) []wordIssue {
	lr := v.LessonReport()
	if lr == nil {
		return nil
	}
	var issues []wordIssue
	for row, problems := range lr.WordProblems {
		for _, problem := range problems {
			text := wordProblemTexts[problem]
			issues = append(issues, wordIssue{
				Key:    fmt.Sprintf("%d-%s", row, problem),
				Text:   fmt.Sprintf("第 %d 列：%s", row+1, text.text),
				Row:    row,
				Column: text.column,
			})
		}
	}
	return issues
}

func packText(v *editor.View) string {
	match := v.WordPreview().Match
	switch {
	case v.Vocab == nil:
		return "沒有載入字庫（--data-dir），看不出這個字會不會跟字庫共用。"
	case !match.Matched:
		return "字庫沒有這個字，會用你寫的讀音和意思。"
	case match.HasAudio:
		return "跟字庫的字共用進度和音檔，單字練習用字庫的意思。"
	}
	return "跟字庫的字共用進度，沒有音檔，單字練習用字庫的意思。"
}

func previewNote(v *editor.View) string {
	if v.Lesson() == nil {
		return "先選一課。"
	}
	if v.Word() == nil {
		return "在最後一列打字，就會新增一個單字。"
	}
	switch preview := v.WordPreview(); {
	case len(preview.Questions) == 0:
		return "這個字不會出題，要有假名讀音才行。"
	case preview.Mismatch:
		return "假名跟漢字後面的假名對不上，所以不考漢字的讀音。"
	default:
		return packText(v)
	}
}

func (t *wordTable) question(i int) fluidui.Element {
	line := func(text func(editor.WordQuestion) string) *ref[string] {
		return show(t.s.session, func(v *editor.View) string {
			if questions := v.WordPreview().Questions; i < len(questions) {
				return text(questions[i])
			}
			return ""
		})
	}
	choices := line(func(q editor.WordQuestion) string {
		if len(q.Choices) == 0 {
			return ""
		}
		return "其他選項像是 " + strings.Join(q.Choices, "、")
	})
	return fluidui.FlexColumn(
		fluidui.Text("").BindText(line(func(q editor.WordQuestion) string { return wordDrillTexts[q.Drill] })).FontSize(13).Muted(),
		fluidui.Text("").BindText(line(func(q editor.WordQuestion) string {
			return fallback(q.Prompt, "（空白）") + " → " + fallback(q.Answer, "（空白）")
		})).FontSize(15),
		fluidui.Text("").BindText(choices).FontSize(13).Muted().BindVisible(show(t.s.session, func(v *editor.View) bool { return choices.get(v) != "" })),
	).Gap(2).Fluid().BindVisible(show(t.s.session, func(v *editor.View) bool { return i < len(v.WordPreview().Questions) }))
}

func (t *wordTable) build() fluidui.Element {
	s := t.s
	issues := show(s.session, wordIssues)
	hasIssues := show(s.session, func(v *editor.View) bool { return len(wordIssues(v)) > 0 })

	table := fluidui.FlexColumn(
		t.header(),
		fluidui.List(show(s.session, wordRows), t.row).Key(func(r wordRow) string { return r.Key }).Select(t.selected()).ID(wordListID).Grow(1).MinHeight(fluidui.Px(0)),
	).Gap(4).Grow(1).MinWidth(fluidui.Px(0)).MinHeight(fluidui.Px(0))

	side := fluidui.FlexColumn(
		fluidui.Text("app 會這樣出題").Weight(600).FontSize(14),
		fluidui.FlexColumn(t.question(0), t.question(1), t.question(2), t.question(3)).Gap(10).Fluid(),
		fluidui.Text("").BindText(show(s.session, previewNote)).FontSize(13).Muted(),
		fluidui.Button("試聽單字").Variant(fluidui.Outline).BindEnabled(show(s.session, func(v *editor.View) bool { return v.Word() != nil })).Do(s.previewActiveWord),
		fluidui.FlexColumn(
			fluidui.NewSeparator(),
			fluidui.Text("這一課的單字問題").Weight(600).FontSize(14),
			fluidui.List(issues, t.issue).Key(func(i wordIssue) string { return i.Key }).Grow(1).MinHeight(fluidui.Px(0)),
		).Gap(8).Grow(1).MinHeight(fluidui.Px(0)).Fluid().BindVisible(hasIssues),
	).Width(fluidui.Px(270)).NoShrink().Gap(10).MinHeight(fluidui.Px(0))

	return fluidui.FlexRow(table, fluidui.NewSeparator(), side).Gap(12).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func (t *wordTable) header() fluidui.Element {
	cells := make([]fluidui.Element, 0, len(wordColumns)+2)
	for _, c := range wordColumns {
		cells = append(cells, wordCell(c.grow, fluidui.Text(c.title).FontSize(13).Weight(500).Muted()))
	}
	cells = append(cells,
		fluidui.FlexRow(fluidui.Text("狀態").FontSize(13).Weight(500).Muted()).Width(fluidui.Px(statusWidth)).NoShrink(),
		fluidui.FlexRow().Width(fluidui.Px(deleteWidth)).NoShrink())
	return fluidui.FlexRow(cells...).Gap(6).Padding(0, 10).Align(fluidui.AlignCenter).NoShrink().Fluid()
}

func wordCell(grow float64, content fluidui.Element) fluidui.Element {
	return fluidui.FlexRow(content).Grow(grow).Basis(fluidui.Px(0)).MinWidth(fluidui.Px(0))
}

func (t *wordTable) row(r wordRow) fluidui.Element {
	s := t.s
	cells := make([]fluidui.Element, 0, len(wordColumns)+2)
	for i, c := range wordColumns {
		cells = append(cells, wordCell(c.grow, t.input(r, i)))
	}
	problem := show(s.session, func(v *editor.View) string { return wordProblem(v, r.Index) })
	cells = append(cells,
		fluidui.FlexRow(
			fluidui.Text("").BindText(problem).FontSize(13).Tone(fluidui.ToneDestructive).Truncate(),
			fluidui.Text("").BindText(show(s.session, func(v *editor.View) string { return wordSource(v, r.Index) })).FontSize(13).Muted(),
		).Width(fluidui.Px(statusWidth)).NoShrink())
	mark := "×"
	if r.Blank {
		mark = ""
	}
	remove := fluidui.FlexRow(
		fluidui.Button(mark).Variant(fluidui.Ghost).Disabled(r.Blank).OnClick(func() { t.remove(r.Index) }),
	).Width(fluidui.Px(deleteWidth)).NoShrink()
	return fluidui.FlexRow(append(cells, remove)...).Gap(6).Align(fluidui.AlignCenter).Fluid()
}

func (t *wordTable) input(r wordRow, column int) fluidui.Element {
	placeholder := ""
	if r.Blank {
		placeholder = "+ " + wordColumns[column].title
	}
	cell := fluidui.Input().ID(wordColumns[column].field).Placeholder(placeholder).BindValue(t.cell(r.Index, column)).FontSize(14).Fluid()
	label := cellLabel(r.Index, column)
	cell.Widget.Accessibility = &fluidui.AccessibilityOptions{Label: &label}
	cell.Widget.OnKey = func(key fluidui.Key, mods fluidui.Modifiers) bool { return t.key(r.Index, column, key, mods) }
	previous := cell.Widget.OnEvent
	cell.Widget.OnEvent = func(e fluidui.Event) {
		if previous != nil {
			previous(e)
		}
		switch e.Type {
		case fluidui.Focus:
			t.target, t.composing = "", false
			t.s.session.SelectWord(r.Index)
		case fluidui.CompositionChange:
			composition, _ := e.Value.(fluidui.TextComposition)
			t.composing = composition.Text != ""
		}
	}
	return cell
}

func cellLabel(row, column int) string {
	return fmt.Sprintf("第 %d 列 %s", row+1, wordColumns[column].title)
}

func (t *wordTable) key(row, column int, key fluidui.Key, mods fluidui.Modifiers) bool {
	if t.s.view == nil || t.composing || mods.Control || mods.Meta || mods.Alt {
		return false
	}
	switch {
	case key == fluidui.KeyTab && mods.Shift:
		column--
	case key == fluidui.KeyTab:
		column++
	case key == fluidui.KeyEnter && !mods.Shift:
		row, column = row+1, 0
	case key == fluidui.KeyUp:
		row--
	case key == fluidui.KeyDown:
		row++
	default:
		return false
	}
	if column < 0 {
		row, column = row-1, len(wordColumns)-1
	}
	if column == len(wordColumns) {
		row, column = row+1, 0
	}
	if row < 0 || row >= len(wordRows(t.s.session.View())) {
		return key != fluidui.KeyTab
	}
	t.s.session.SelectWord(row)
	t.target = cellLabel(row, column)
	t.reach(t.s.view.UI, column, t.target, focusTries)
	return true
}

func (t *wordTable) focus(row, column int) {
	if t.s.view == nil {
		return
	}
	t.s.session.SelectWord(row)
	ui, label := t.s.view.UI, cellLabel(row, column)
	ui.Post(func() {
		t.target = label
		t.reach(ui, column, label, focusTries)
	})
}

func (t *wordTable) reach(ui *fluidui.UI, column int, label string, tries int) {
	if t.target != label {
		return
	}
	for slot := 0; ; slot++ {
		w, ok := ui.Lookup(fmt.Sprintf("%s:row:%d:%s", wordListID, slot, wordColumns[column].field))
		if !ok {
			break
		}
		if *w.Accessibility.Label == label && ui.Focus(w.ID) == nil {
			_, _ = ui.DispatchEditCommand(ui.CurrentEditTarget(), fluidui.EditSelectAll)
			return
		}
	}
	if tries > 0 {
		ui.Post(func() { t.reach(ui, column, label, tries-1) })
	}
}

func (t *wordTable) remove(row int) {
	t.s.session.SelectWord(row)
	t.s.session.DeleteWord()
	t.s.statusText.Set("Deleted a word. Undo brings it back.")
}

func (t *wordTable) issue(i wordIssue) fluidui.Element {
	return fluidui.FlexRow(
		fluidui.Button(i.Text).Variant(fluidui.Link).OnClick(func() { t.focus(i.Row, i.Column) }),
	).Fluid()
}
