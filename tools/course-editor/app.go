package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/skins"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

type listRow struct {
	Key   string
	Title string
	Meta  string
	Index int
}

func rowKey(r listRow) string { return r.Key }

type studio struct {
	app     *application.App
	win     *application.WebviewWindow
	view    *window.View
	family  skins.Family
	dark    bool
	session *editor.Session
	tts     *editor.TTSClient
	player  *editor.AudioPlayer
	ask     func(question) string
	drafts  *drafts

	fileMu         sync.Mutex
	closeMu        sync.Mutex
	closeAsking    bool
	closeConfirmed bool

	activeTab    *fluidui.Property[string]
	statusText   *fluidui.Property[string]
	themeLabel   *fluidui.Property[string]
	selectedBook *fluidui.Property[string]
	imeSingle    *fluidui.Property[string]
	imeMulti     *fluidui.Property[string]

	fileInfoText   *ref[string]
	summaryText    *ref[string]
	hasFolderBooks *ref[bool]
	bookOptions    *ref[[]fluidui.SelectOption]
	bookTitle      *ref[string]
	bookSeries     *ref[string]
	bookVolume     *ref[string]
	canUndo        *ref[bool]
	canRedo        *ref[bool]

	lessonRows    *ref[[]listRow]
	lessonSelect  *ref[listRow]
	hasLesson     *ref[bool]
	lessonNumber  *ref[string]
	lessonError   *ref[string]
	lessonInvalid *ref[bool]
	lessonTitle   *ref[string]
	lessonSummary *ref[string]
	verbForms     map[string]*ref[bool]
	adjForms      map[string]*ref[bool]

	wordRows   *ref[[]listRow]
	wordSelect *ref[listRow]
	hasWord    *ref[bool]
	wordJA     *ref[string]
	wordKana   *ref[string]
	wordZH     *ref[string]
	wordPOS    *ref[string]
	wordHint   *ref[string]

	exampleRows   *ref[[]listRow]
	exampleSelect *ref[listRow]
	hasExample    *ref[bool]
	exampleJA     *ref[string]
	exampleZH     *ref[string]
	orderPreview  *ref[string]

	dialogueRows    *ref[[]listRow]
	dialogueSelect  *ref[listRow]
	hasDialogue     *ref[bool]
	dialogueSpeaker *ref[string]
	dialogueJA      *ref[string]
	dialogueZH      *ref[string]
	dialogueSummary *ref[string]

	grammarBook    *ref[string]
	grammarRows    *ref[[]listRow]
	grammarSelect  *ref[listRow]
	hasPoint       *ref[bool]
	grammarKey     *ref[string]
	grammarTitle   *ref[string]
	grammarPattern *ref[string]
	grammarNote    *ref[string]
	grammarBlanks  *ref[string]
	grammarOptions *ref[string]
	grammarAlike   *ref[string]
	grammarPreview *ref[string]
	pointCanMove   *ref[bool]

	imeReport *fluidui.Property[string]
	diagRows  *ref[[]listRow]
}

func newStudio(app *application.App, session *editor.Session, family skins.Family, dark bool, fontLabel string, tts *editor.TTSClient, store *editor.DraftStore) *studio {
	s := &studio{
		app:          app,
		family:       family,
		dark:         dark,
		session:      session,
		tts:          tts,
		player:       &editor.AudioPlayer{},
		activeTab:    fluidui.NewProperty(string(editor.AreaLesson)),
		statusText:   fluidui.NewProperty(initialStatusText(fontLabel, session.View().Vocab)),
		themeLabel:   fluidui.NewProperty(themeButtonLabel(dark)),
		selectedBook: fluidui.NewProperty(session.View().Folder.Active),
		imeSingle:    fluidui.NewProperty(""),
		imeMulti:     fluidui.NewProperty(""),
		imeReport:    fluidui.NewProperty(""),
	}
	s.ask = s.askInDialog
	s.drafts = newDrafts(session, store, s.draftFailed)
	s.bindBook()
	s.bindLesson()
	s.bindWord()
	s.bindExample()
	s.bindDialogue()
	s.bindGrammar()

	s.selectedBook.Watch(func(key string) {
		if key != "" && key != session.View().Folder.Active {
			go s.switchFolderBook(key)
		}
	})
	session.Watch(func() { s.selectedBook.Set(session.View().Folder.Active) })
	session.Watch(s.updateWindowTitle)
	s.imeSingle.Watch(func(string) { s.updateIMEReport() })
	s.imeMulti.Watch(func(string) { s.updateIMEReport() })
	s.updateIMEReport()
	return s
}

func (s *studio) bindBook() {
	s.fileInfoText = show(s.session, fileInfo)
	s.summaryText = show(s.session, summary)
	s.hasFolderBooks = show(s.session, func(v *editor.View) bool { return len(v.Folder.Books) > 0 })
	s.bookOptions = show(s.session, bookOptions)
	s.canUndo = show(s.session, func(v *editor.View) bool { return v.CanUndo })
	s.canRedo = show(s.session, func(v *editor.View) bool { return v.CanRedo })
	s.diagRows = show(s.session, diagnosticRows)

	s.bookTitle = show(s.session, func(v *editor.View) string { return v.Book.Book })
	s.bookTitle.set = func(text string) { s.session.EditBook("title", func(b *course.File) { b.Book = text }) }
	s.bookSeries = show(s.session, func(v *editor.View) string { return v.Book.Series })
	s.bookSeries.set = func(text string) { s.session.EditBook("series", func(b *course.File) { b.Series = text }) }
	s.bookVolume = parsed(s.session, &typedText{}, atBook, func(v *editor.View) string {
		if v.Book.Volume <= 0 {
			return ""
		}
		return strconv.Itoa(v.Book.Volume)
	}, func(text string) {
		volume := 0
		if text = strings.TrimSpace(text); text != "" {
			var err error
			if volume, err = strconv.Atoi(text); err != nil {
				s.statusText.Set("Invalid volume number: " + text)
				return
			}
		}
		s.session.EditBook("volume", func(b *course.File) { b.Volume = volume })
	})
}

func (s *studio) bindLesson() {
	s.lessonRows = show(s.session, lessonRows)
	s.lessonSelect = selection(s.session, lessonRows, func(v *editor.View) int { return v.Selection.Lesson }, s.session.SelectLesson)
	s.hasLesson = show(s.session, func(v *editor.View) bool { return v.Lesson() != nil })
	s.lessonSummary = show(s.session, lessonSummary)

	typed := &typedText{}
	s.lessonNumber = parsed(s.session, typed, atLesson, lessonNumber, func(text string) {
		if number, err := strconv.Atoi(strings.TrimSpace(text)); err == nil {
			_ = s.session.RenumberLesson(number)
		}
	})
	s.lessonError = show(s.session, func(v *editor.View) string {
		text, pending := typed.pending(lessonNumber(v), atLesson(v))
		if !pending {
			return ""
		}
		number, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return "Enter a number. The lesson keeps its old one."
		}
		if err := v.CheckLessonNumber(v.Selection.Lesson, number); err != nil {
			return err.Error()
		}
		return ""
	})
	s.lessonInvalid = show(s.session, func(v *editor.View) bool { return s.lessonError.get(v) != "" })

	s.lessonTitle = field(s.session, (*editor.View).Lesson, func(l *course.FileLesson) *string { return &l.Title }, "title", s.session.EditLesson)
	s.verbForms = make(map[string]*ref[bool], len(jpcourse.VerbForms))
	for _, form := range jpcourse.VerbForms {
		s.verbForms[form] = show(s.session, func(v *editor.View) bool {
			l := v.Lesson()
			return l != nil && slices.Contains(l.VerbForms, form)
		})
		s.verbForms[form].set = func(bool) { s.session.ToggleVerbForm(form) }
	}
	s.adjForms = make(map[string]*ref[bool], len(jpcourse.AdjForms))
	for _, form := range jpcourse.AdjForms {
		s.adjForms[form] = show(s.session, func(v *editor.View) bool {
			l := v.Lesson()
			return l != nil && slices.Contains(l.AdjectiveForms, form)
		})
		s.adjForms[form].set = func(bool) { s.session.ToggleAdjForm(form) }
	}
}

func (s *studio) bindWord() {
	text := func(name string, of func(*course.FileWord) *string) *ref[string] {
		return field(s.session, (*editor.View).Word, of, name, s.session.EditWord)
	}
	s.wordRows = show(s.session, wordRows)
	s.wordSelect = selection(s.session, wordRows, func(v *editor.View) int { return v.Selection.Word }, s.session.SelectWord)
	s.hasWord = show(s.session, func(v *editor.View) bool { return v.Word() != nil })
	s.wordJA = text("ja", func(w *course.FileWord) *string { return &w.Target })
	s.wordKana = text("kana", func(w *course.FileWord) *string { return &w.Reading })
	s.wordZH = text("zh", func(w *course.FileWord) *string { return &w.Meaning })
	s.wordPOS = text("pos", func(w *course.FileWord) *string { return &w.POS })
	s.wordHint = show(s.session, wordHint)
}

func (s *studio) bindExample() {
	text := func(name string, of func(*course.FileExample) *string) *ref[string] {
		return field(s.session, (*editor.View).Example, of, name, s.session.EditExample)
	}
	s.exampleRows = show(s.session, exampleRows)
	s.exampleSelect = selection(s.session, exampleRows, func(v *editor.View) int { return v.Selection.Example }, s.session.SelectExample)
	s.hasExample = show(s.session, func(v *editor.View) bool { return v.Example() != nil })
	s.exampleJA = text("ja", func(e *course.FileExample) *string { return &e.Target })
	s.exampleZH = text("zh", func(e *course.FileExample) *string { return &e.Meaning })
	s.orderPreview = show(s.session, orderPreview)
}

func (s *studio) bindDialogue() {
	text := func(name string, of func(*course.FileLine) *string) *ref[string] {
		return field(s.session, (*editor.View).Line, of, name, s.session.EditLine)
	}
	s.dialogueRows = show(s.session, dialogueRows)
	s.dialogueSelect = selection(s.session, dialogueRows, func(v *editor.View) int { return v.Selection.Line }, s.session.SelectLine)
	s.hasDialogue = show(s.session, func(v *editor.View) bool { return v.Line() != nil })
	s.dialogueSpeaker = text("speaker", func(l *course.FileLine) *string { return &l.Speaker })
	s.dialogueJA = text("ja", func(l *course.FileLine) *string { return &l.Target })
	s.dialogueZH = text("zh", func(l *course.FileLine) *string { return &l.Meaning })
	s.dialogueSummary = show(s.session, dialogueSummary)
}

func (s *studio) bindGrammar() {
	text := func(name string, of func(*course.GrammarPointDef) *string) *ref[string] {
		return field(s.session, (*editor.View).Point, of, name, s.session.EditPoint)
	}
	lines := func(name string, format func(*course.GrammarPointDef) string, apply func(*course.GrammarPointDef, string)) *ref[string] {
		return parsed(s.session, &typedText{}, atPoint, func(v *editor.View) string {
			if p := v.Point(); p != nil {
				return format(p)
			}
			return ""
		}, func(text string) {
			s.session.EditPoint(name, func(p *course.GrammarPointDef) { apply(p, text) })
		})
	}
	s.grammarBook = show(s.session, func(v *editor.View) string { return v.Grammar.Book })
	s.grammarBook.set = s.session.EditGrammarBook
	s.grammarRows = show(s.session, grammarRows)
	s.grammarSelect = selection(s.session, grammarRows, func(v *editor.View) int { return v.Selection.Point }, s.session.SelectPoint)
	s.hasPoint = show(s.session, func(v *editor.View) bool { return v.Point() != nil })
	s.grammarKey = text("key", func(p *course.GrammarPointDef) *string { return &p.Key })
	s.grammarTitle = text("title", func(p *course.GrammarPointDef) *string { return &p.Title })
	s.grammarPattern = text("pattern", func(p *course.GrammarPointDef) *string { return &p.Pattern })
	s.grammarNote = text("note", func(p *course.GrammarPointDef) *string { return &p.Note })
	s.grammarBlanks = lines("blanks",
		func(p *course.GrammarPointDef) string { return strings.Join(p.Blanks, "\n") },
		func(p *course.GrammarPointDef, text string) { p.Blanks = splitLines(text) })
	s.grammarOptions = lines("options",
		func(p *course.GrammarPointDef) string { return strings.Join(p.Options, "\n") },
		func(p *course.GrammarPointDef, text string) { p.Options = splitLines(text) })
	s.grammarAlike = lines("alike",
		func(p *course.GrammarPointDef) string { return formatAlikeGroups(p.Alike) },
		func(p *course.GrammarPointDef, text string) { p.Alike = parseAlikeGroups(text) })
	s.grammarPreview = show(s.session, grammarPreview)
	s.pointCanMove = show(s.session, func(v *editor.View) bool {
		return v.Point() != nil && v.Report().Grammar[v.Selection.Point].NoLesson
	})
}

func selection(session *editor.Session, rows func(*editor.View) []listRow, selected func(*editor.View) int, choose func(int)) *ref[listRow] {
	return &ref[listRow]{
		session: session,
		get: func(v *editor.View) listRow {
			idx := selected(v)
			for _, r := range rows(v) {
				if r.Index == idx {
					return r
				}
			}
			return listRow{}
		},
		set: func(r listRow) {
			if r.Key != "" {
				choose(r.Index)
			}
		},
	}
}

func field[T any](session *editor.Session, selected func(*editor.View) *T, of func(*T) *string, name string, edit func(string, func(*T))) *ref[string] {
	return &ref[string]{
		session: session,
		get: func(v *editor.View) string {
			if it := selected(v); it != nil {
				return *of(it)
			}
			return ""
		},
		set: func(text string) { edit(name, func(it *T) { *of(it) = text }) },
	}
}

func lessonNumber(v *editor.View) string {
	if l := v.Lesson(); l != nil {
		return strconv.Itoa(l.Lesson)
	}
	return ""
}

func initialStatusText(fontLabel string, vocab *editor.VocabCatalog) string {
	if vocab != nil {
		return fmt.Sprintf("Ready | Font: %s | Pack: %d words", fontLabel, vocab.Count())
	}
	return "Ready | Font: " + fontLabel
}

func themeButtonLabel(dark bool) string {
	if dark {
		return "Switch to Light"
	}
	return "Switch to Dark"
}

func (s *studio) toggleTheme() {
	s.dark = !s.dark
	s.themeLabel.Set(themeButtonLabel(s.dark))
	if s.view != nil {
		if s.dark {
			s.view.Theme = s.family.Dark
		} else {
			s.view.Theme = s.family.Light
		}
		s.view.Invalidate()
	}
}

func (s *studio) updateWindowTitle() {
	if s.win == nil {
		return
	}
	v := s.session.View()
	title := windowTitleBase
	if strings.TrimSpace(v.Book.Book) != "" {
		title = v.Book.Book + dirtyStar(v.Dirty()) + " — " + windowTitleBase
	}
	s.win.SetTitle(title)
}

func (s *studio) deleteLesson() {
	l := s.session.View().Lesson()
	if l != nil && s.session.DeleteLesson() {
		s.statusText.Set(fmt.Sprintf("Deleted lesson %d. Undo brings it back.", l.Lesson))
	}
}

func (s *studio) undo() { s.travel(s.session.Undo, "undo", "Undid the last change.") }

func (s *studio) redo() { s.travel(s.session.Redo, "redo", "Did the change again.") }

func (s *studio) travel(move func() (editor.Area, bool), name, done string) {
	area, ok := move()
	if !ok {
		s.statusText.Set("Nothing to " + name + ".")
		return
	}
	if area != editor.AreaBook {
		s.activeTab.Set(string(area))
	}
	s.statusText.Set(done)
	s.landFocusedText()
}

func (s *studio) landFocusedText() {
	if s.view == nil {
		return
	}
	ui := s.view.UI
	ui.Post(func() {
		id := ui.Focused()
		ui.Blur()
		if id != "" {
			ui.FocusWidget(id)
		}
	})
}
