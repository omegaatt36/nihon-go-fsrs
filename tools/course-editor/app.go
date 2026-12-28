package main

import (
	"fmt"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/skins"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

type listRow struct {
	Key   string
	Title string
	Meta  string
	Index int
}

type numberEdit struct {
	points []int
}

func rowKey(r listRow) string { return r.Key }

type studio struct {
	mu     sync.Mutex
	fileMu sync.Mutex
	app    *application.App
	win    *application.WebviewWindow
	view   *window.View
	family skins.Family
	dark   bool

	ws *editor.Workspace

	folderDir     string
	folderBooks   []editor.BookSlot
	activeBookKey string
	vocab         *editor.VocabCatalog
	tts           *editor.TTSClient
	player        *editor.AudioPlayer

	activeTab         *fluidui.Property[string]
	activeLessonIdx   int
	activeWordIdx     int
	activeExampleIdx  int
	activeDialogueIdx int
	activeGrammarIdx  int
	numberEdit        *numberEdit

	loading        bool
	closeAsking    bool
	closeConfirmed bool
	ask            func(question) bool

	hasLesson   *fluidui.Property[bool]
	hasWord     *fluidui.Property[bool]
	hasExample  *fluidui.Property[bool]
	hasDialogue *fluidui.Property[bool]
	hasPoint    *fluidui.Property[bool]

	fileInfoText *fluidui.Property[string]
	summaryText  *fluidui.Property[string]
	statusText   *fluidui.Property[string]
	themeLabel   *fluidui.Property[string]

	hasFolderBooks *fluidui.Property[bool]
	bookOptions    *fluidui.Property[[]fluidui.SelectOption]
	selectedBook   *fluidui.Property[string]
	bookTitle      *fluidui.Property[string]
	bookSeries     *fluidui.Property[string]
	bookVolume     *fluidui.Property[string]
	lessonRows     *fluidui.Property[[]listRow]
	lessonSelect   *fluidui.Property[listRow]

	lessonNumber  *fluidui.Property[string]
	lessonError   *fluidui.Property[string]
	lessonInvalid *fluidui.Property[bool]
	lessonTitle   *fluidui.Property[string]
	lessonSummary *fluidui.Property[string]
	verbFormProps map[string]*fluidui.Property[bool]
	adjFormProps  map[string]*fluidui.Property[bool]

	wordRows   *fluidui.Property[[]listRow]
	wordSelect *fluidui.Property[listRow]
	wordJA     *fluidui.Property[string]
	wordKana   *fluidui.Property[string]
	wordZH     *fluidui.Property[string]
	wordPOS    *fluidui.Property[string]
	wordHint   *fluidui.Property[string]

	exampleRows   *fluidui.Property[[]listRow]
	exampleSelect *fluidui.Property[listRow]
	exampleJA     *fluidui.Property[string]
	exampleZH     *fluidui.Property[string]
	orderPreview  *fluidui.Property[string]

	dialogueRows    *fluidui.Property[[]listRow]
	dialogueSelect  *fluidui.Property[listRow]
	dialogueSpeaker *fluidui.Property[string]
	dialogueJA      *fluidui.Property[string]
	dialogueZH      *fluidui.Property[string]
	dialogueSummary *fluidui.Property[string]

	grammarBook    *fluidui.Property[string]
	grammarRows    *fluidui.Property[[]listRow]
	grammarSelect  *fluidui.Property[listRow]
	grammarKey     *fluidui.Property[string]
	grammarTitle   *fluidui.Property[string]
	grammarPattern *fluidui.Property[string]
	grammarNote    *fluidui.Property[string]
	grammarBlanks  *fluidui.Property[string]
	grammarOptions *fluidui.Property[string]
	grammarAlike   *fluidui.Property[string]
	grammarPreview *fluidui.Property[string]
	pointCanMove   *fluidui.Property[bool]

	imeSingle *fluidui.Property[string]
	imeMulti  *fluidui.Property[string]
	imeReport *fluidui.Property[string]
	diagRows  *fluidui.Property[[]listRow]
}

func newStudio(app *application.App, ws *editor.Workspace, family skins.Family, dark bool, fontLabel string, vocab *editor.VocabCatalog, tts *editor.TTSClient, folderDir string, folderBooks []editor.BookSlot) *studio {
	s := &studio{
		app:              app,
		family:           family,
		dark:             dark,
		ws:               ws,
		folderDir:        folderDir,
		folderBooks:      folderBooks,
		activeBookKey:    ws.CoursePath,
		vocab:            vocab,
		tts:              tts,
		player:           &editor.AudioPlayer{},
		activeTab:        fluidui.NewProperty("forms"),
		activeGrammarIdx: -1,
		hasLesson:        fluidui.NewProperty(false),
		hasWord:          fluidui.NewProperty(false),
		hasExample:       fluidui.NewProperty(false),
		hasDialogue:      fluidui.NewProperty(false),
		hasPoint:         fluidui.NewProperty(false),
		fileInfoText:     fluidui.NewProperty(""),
		summaryText:      fluidui.NewProperty(""),
		statusText:       fluidui.NewProperty(initialStatusText(fontLabel, vocab)),
		themeLabel:       fluidui.NewProperty(themeButtonLabel(dark)),
		hasFolderBooks:   fluidui.NewProperty(len(folderBooks) > 0),
		bookOptions:      fluidui.NewProperty[[]fluidui.SelectOption](nil),
		selectedBook:     fluidui.NewProperty(""),
		bookTitle:        fluidui.NewProperty(""),
		bookSeries:       fluidui.NewProperty(""),
		bookVolume:       fluidui.NewProperty(""),
		lessonRows:       fluidui.NewProperty[[]listRow](nil),
		lessonSelect:     fluidui.NewProperty(listRow{}),
		lessonNumber:     fluidui.NewProperty(""),
		lessonError:      fluidui.NewProperty(""),
		lessonInvalid:    fluidui.NewProperty(false),
		lessonTitle:      fluidui.NewProperty(""),
		lessonSummary:    fluidui.NewProperty(""),
		verbFormProps:    make(map[string]*fluidui.Property[bool], len(jpcourse.VerbForms)),
		adjFormProps:     make(map[string]*fluidui.Property[bool], len(jpcourse.AdjForms)),
		wordRows:         fluidui.NewProperty[[]listRow](nil),
		wordSelect:       fluidui.NewProperty(listRow{}),
		wordJA:           fluidui.NewProperty(""),
		wordKana:         fluidui.NewProperty(""),
		wordZH:           fluidui.NewProperty(""),
		wordPOS:          fluidui.NewProperty(""),
		wordHint:         fluidui.NewProperty(""),
		exampleRows:      fluidui.NewProperty[[]listRow](nil),
		exampleSelect:    fluidui.NewProperty(listRow{}),
		exampleJA:        fluidui.NewProperty(""),
		exampleZH:        fluidui.NewProperty(""),
		orderPreview:     fluidui.NewProperty(""),
		dialogueRows:     fluidui.NewProperty[[]listRow](nil),
		dialogueSelect:   fluidui.NewProperty(listRow{}),
		dialogueSpeaker:  fluidui.NewProperty(""),
		dialogueJA:       fluidui.NewProperty(""),
		dialogueZH:       fluidui.NewProperty(""),
		dialogueSummary:  fluidui.NewProperty(""),
		grammarBook:      fluidui.NewProperty(""),
		grammarRows:      fluidui.NewProperty[[]listRow](nil),
		grammarSelect:    fluidui.NewProperty(listRow{}),
		grammarKey:       fluidui.NewProperty(""),
		grammarTitle:     fluidui.NewProperty(""),
		grammarPattern:   fluidui.NewProperty(""),
		grammarNote:      fluidui.NewProperty(""),
		grammarBlanks:    fluidui.NewProperty(""),
		grammarOptions:   fluidui.NewProperty(""),
		grammarAlike:     fluidui.NewProperty(""),
		grammarPreview:   fluidui.NewProperty(""),
		pointCanMove:     fluidui.NewProperty(false),
		imeSingle:        fluidui.NewProperty(""),
		imeMulti:         fluidui.NewProperty(""),
		imeReport:        fluidui.NewProperty(""),
		diagRows:         fluidui.NewProperty[[]listRow](nil),
	}
	s.ask = s.askInDialog
	for _, f := range jpcourse.VerbForms {
		s.verbFormProps[f] = fluidui.NewProperty(false)
	}
	for _, f := range jpcourse.AdjForms {
		s.adjFormProps[f] = fluidui.NewProperty(false)
	}

	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	s.wireWatchers()
	s.updateIMEReport()
	return s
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
