package main

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

type wordsPage struct {
	t  *testing.T
	s  *studio
	ui *fluidui.UI
}

func openWordsPage(t *testing.T, ws *editor.Workspace) *wordsPage {
	t.Helper()
	p := &wordsPage{t: t, s: newTestStudio(ws), ui: fluidui.NewUI()}
	p.s.view = &window.View{UI: p.ui}
	p.ui.MeasureWidget = func(w *fluidui.Widget) (float64, float64) {
		return float64(utf8.RuneCountInString(w.Text)) * 14, 32
	}
	p.ui.Viewport = fluidui.Rect{W: 1000, H: 600}
	if err := p.ui.AddTree(fluidui.FlexColumn(p.s.words.build()).Size(1000, 600)); err != nil {
		t.Fatal(err)
	}
	p.settle()
	return p
}

func (p *wordsPage) settle() {
	p.t.Helper()
	for range focusTries {
		p.ui.Flush()
		if err := p.ui.Layout(p.ui.Viewport); err != nil {
			p.t.Fatal(err)
		}
		p.ui.Update(0)
	}
}

func (p *wordsPage) press(key fluidui.Key) {
	p.ui.KeyDown(key, false)
	p.settle()
}

func (p *wordsPage) write(text string) {
	p.ui.TextInput(text)
	p.settle()
}

func (p *wordsPage) at() string {
	if w, ok := p.ui.Lookup(p.ui.Focused()); ok && w.Accessibility != nil && w.Accessibility.Label != nil {
		return *w.Accessibility.Label
	}
	return "nowhere: " + p.ui.Focused()
}

func (p *wordsPage) wantAt(row, column int) {
	p.t.Helper()
	if want := cellLabel(row, column); p.at() != want {
		p.t.Fatalf("in %q, want %q", p.at(), want)
	}
}

func (p *wordsPage) words() string {
	var out []string
	for _, w := range p.s.session.View().Lesson().Words {
		out = append(out, strings.Join([]string{w.Target, w.Reading, w.Meaning, w.POS}, "/"))
	}
	return strings.Join(out, " ")
}

func TestTypingWordsWithoutLeavingTheKeyboard(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.Book.Lessons[0].Words = ws.Book.Lessons[0].Words[:1]
	p := openWordsPage(t, ws)
	p.s.words.focus(1, 0)
	p.settle()
	p.wantAt(1, 0)
	for _, word := range [][3]string{{"店", "みせ", "店"}, {"本", "ほん", "書"}} {
		p.write(word[0])
		p.press(fluidui.KeyTab)
		p.write(word[1])
		p.press(fluidui.KeyTab)
		p.write(word[2])
		p.press(fluidui.KeyEnter)
	}
	p.wantAt(3, 0)
	if want := "駅/えき/車站/名詞 店/みせ/店/名詞 本/ほん/書/名詞"; p.words() != want {
		t.Fatalf("words %s, want %s", p.words(), want)
	}
	for range 3 {
		p.s.undo()
	}
	p.settle()
	p.wantAt(2, 0)
	if want := "駅/えき/車站/名詞 店/みせ/店/名詞"; p.words() != want {
		t.Fatalf("after undo %s, want %s", p.words(), want)
	}
}

func TestFastTypingLandsInTheNextCell(t *testing.T) {
	p := openWordsPage(t, editor.NewTemplateWorkspace())
	p.s.words.focus(1, 0)
	p.settle()
	p.ui.KeyDown(fluidui.KeyTab, false)
	p.ui.TextInput("ふだ")
	p.ui.KeyDown(fluidui.KeyEnter, false)
	p.ui.TextInput("列車")
	p.settle()
	if want := "駅/えき/車站/名詞 切符/ふだ/車票/名詞 列車/でんしゃ/電車/名詞 買う/かう/買/動詞I"; p.words() != want {
		t.Fatalf("words %s, want %s", p.words(), want)
	}
}

func TestMovingBetweenWordCells(t *testing.T) {
	p := openWordsPage(t, editor.NewTemplateWorkspace())
	p.s.words.focus(1, 1)
	p.settle()
	p.press(fluidui.KeyDown)
	p.wantAt(2, 1)
	if got := p.s.session.View().Selection.Word; got != 2 {
		t.Errorf("the preview is still on word %d", got)
	}
	p.press(fluidui.KeyUp)
	p.press(fluidui.KeyUp)
	p.press(fluidui.KeyUp)
	p.wantAt(0, 1)
	p.ui.KeyDown(fluidui.KeyTab, true)
	p.settle()
	p.wantAt(0, 0)
	for range 4 {
		p.press(fluidui.KeyTab)
	}
	p.wantAt(1, 0)
}

func TestKeysStayWithTheInputMethodWhileComposing(t *testing.T) {
	p := openWordsPage(t, editor.NewTemplateWorkspace())
	p.s.words.focus(4, 1)
	p.settle()
	session := p.ui.BeginTextInput()
	if session == nil || !session.Update(fluidui.TextComposition{Text: "えk", SelectionStart: 2, SelectionEnd: 2}) {
		t.Fatal("the cell takes no input method")
	}
	p.settle()
	for _, key := range []fluidui.Key{fluidui.KeyEnter, fluidui.KeyDown, fluidui.KeyUp} {
		p.press(key)
		p.wantAt(4, 1)
	}
	if len(p.s.session.View().Lesson().Words) != 4 {
		t.Fatal("unfinished text became a word")
	}
	if !session.Valid() {
		session = p.ui.BeginTextInput()
	}
	if !session.Commit(fluidui.TextInputCommit{Text: "えき"}) {
		t.Fatal("the text was not taken")
	}
	p.settle()
	if got := p.s.session.View().WordAt(4); got == nil || got.Reading != "えき" {
		t.Fatalf("word %+v after the input method finished", got)
	}
	p.wantAt(4, 1)
	p.press(fluidui.KeyEnter)
	p.wantAt(5, 0)
}

func TestLongLessonReachesItsLastRow(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	for i := range 200 {
		row := ws.AddWord(0)
		ws.Book.Lessons[0].Words[row].Target = fmt.Sprint("語", i)
	}
	p := openWordsPage(t, ws)
	p.s.words.focus(204, 0)
	p.settle()
	p.wantAt(204, 0)
	p.s.words.focus(0, 2)
	p.settle()
	p.wantAt(0, 2)
}

func TestDeletedWordComesBack(t *testing.T) {
	p := openWordsPage(t, editor.NewTemplateWorkspace())
	before := p.words()
	p.s.words.remove(1)
	p.settle()
	if len(p.s.session.View().Lesson().Words) != 3 {
		t.Fatalf("words %s", p.words())
	}
	p.s.undo()
	p.settle()
	if p.words() != before {
		t.Fatalf("after undo %s", p.words())
	}
}

func TestWordProblemsLeadToTheirCell(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.Book.Lessons[0].Words[2].Reading = ""
	p := openWordsPage(t, ws)
	issues := wordIssues(p.s.session.View())
	if len(issues) != 1 || issues[0].Text != "第 3 列：缺假名" {
		t.Fatalf("issues %+v", issues)
	}
	p.s.words.focus(issues[0].Row, issues[0].Column)
	p.settle()
	p.wantAt(2, 1)
	p.write("でんしゃ")
	p.s.undo()
	p.settle()
	p.wantAt(2, 1)
	if v := p.s.session.View(); len(v.WordPreview().Questions) != 1 || wordProblem(v, 2) != "缺假名" {
		t.Errorf("asks %+v with problem %q", v.WordPreview().Questions, wordProblem(v, 2))
	}
}
