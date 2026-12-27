package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"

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
	mu     sync.Mutex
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
	activeGrammarIdx  int // index into ws.Grammar.Points; -1 when none

	loading bool

	// Top bar & status properties
	fileInfoText *fluidui.Property[string]
	summaryText  *fluidui.Property[string]
	statusText   *fluidui.Property[string]
	themeLabel   *fluidui.Property[string]

	// Book metadata & lesson list
	hasFolderBooks *fluidui.Property[bool]
	bookOptions    *fluidui.Property[[]fluidui.SelectOption]
	selectedBook   *fluidui.Property[string]
	bookTitle      *fluidui.Property[string]
	bookSeries     *fluidui.Property[string]
	bookVolume     *fluidui.Property[string]
	lessonRows     *fluidui.Property[[]listRow]
	lessonSelect   *fluidui.Property[listRow]

	// Active lesson metadata & forms
	lessonNumber  *fluidui.Property[string]
	lessonTitle   *fluidui.Property[string]
	lessonSummary *fluidui.Property[string]
	verbFormProps map[string]*fluidui.Property[bool]
	adjFormProps  map[string]*fluidui.Property[bool]

	// Words tab
	wordRows   *fluidui.Property[[]listRow]
	wordSelect *fluidui.Property[listRow]
	wordJA     *fluidui.Property[string]
	wordKana   *fluidui.Property[string]
	wordZH     *fluidui.Property[string]
	wordPOS    *fluidui.Property[string]
	wordHint   *fluidui.Property[string]

	// Examples / OrderChunks tab
	exampleRows   *fluidui.Property[[]listRow]
	exampleSelect *fluidui.Property[listRow]
	exampleJA     *fluidui.Property[string]
	exampleZH     *fluidui.Property[string]
	orderPreview  *fluidui.Property[string]

	// Dialogue tab
	dialogueRows    *fluidui.Property[[]listRow]
	dialogueSelect  *fluidui.Property[listRow]
	dialogueSpeaker *fluidui.Property[string]
	dialogueJA      *fluidui.Property[string]
	dialogueZH      *fluidui.Property[string]
	dialogueSummary *fluidui.Property[string]

	// Grammar tab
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

	// IME scratchpad & book diagnostics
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
		imeSingle:        fluidui.NewProperty(""),
		imeMulti:         fluidui.NewProperty(""),
		imeReport:        fluidui.NewProperty(""),
		diagRows:         fluidui.NewProperty[[]listRow](nil),
	}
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

func (s *studio) buildUI() fluidui.Element {
	toolbar := fluidui.FlexRow(
		fluidui.Button("Open Folder").Variant(fluidui.Outline).Do(s.openFolderDialog),
		fluidui.Button("Open Course").Variant(fluidui.Outline).Do(s.openCourseDialog),
		fluidui.Button("Open Grammar").Variant(fluidui.Outline).Do(s.openGrammarDialog),
		fluidui.Button("Save (Ctrl+S)").Variant(fluidui.Default).Do(s.saveAllAction),
		fluidui.Button("New Sample").Variant(fluidui.Ghost).Do(s.resetToSampleAction),
		fluidui.Button("").BindText(s.themeLabel).Variant(fluidui.Ghost).OnClick(s.toggleTheme),
		fluidui.FlexColumn(
			fluidui.Text("").BindText(s.summaryText).Weight(600).FontSize(13),
			fluidui.Text("").BindText(s.fileInfoText).FontSize(11),
		).Grow(1).MinWidth(fluidui.Px(0)).Align(fluidui.AlignEnd),
	).Gap(8).Padding(10, 12).Align(fluidui.AlignCenter).NoShrink().Fluid()

	folderSection := fluidui.FlexColumn(
		fluidui.Text("Folder Books").Weight(600).FontSize(13),
		fluidui.Select().BindOptions(s.bookOptions).BindValue(s.selectedBook).Fluid(),
		fluidui.NewSeparator(),
	).Gap(6).Fluid().BindVisible(s.hasFolderBooks)

	sidebar := fluidui.FlexColumn(
		folderSection,
		fluidui.Text("Book Metadata").Weight(600).FontSize(13),
		labeledField("Book Title", fluidui.Input().Placeholder("Book title").BindValue(s.bookTitle).Fluid()),
		fluidui.FlexRow(
			fluidui.FlexColumn(labeledField("Series", fluidui.Input().Placeholder("Optional series").BindValue(s.bookSeries).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			fluidui.FlexColumn(labeledField("Vol", fluidui.Input().Placeholder("1").BindValue(s.bookVolume).Fluid())).Width(fluidui.Px(68)),
		).Gap(6).Fluid(),
		fluidui.NewSeparator(),
		fluidui.FlexRow(
			fluidui.Text("Lessons").Weight(600).FontSize(13).NoShrink().Grow(1),
			fluidui.Button("+ Add").Variant(fluidui.Secondary).OnClick(s.addLesson),
			fluidui.Button("Del").Variant(fluidui.Destructive).OnClick(s.deleteLesson),
		).Gap(6).Align(fluidui.AlignCenter).Fluid(),
		fluidui.List(s.lessonRows, renderCompactRow).Key(rowKey).Select(s.lessonSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(300)).NoShrink().MinHeight(fluidui.Px(0)).Gap(8).Padding(12)

	tabBar := fluidui.Tabs().
		BindValue(s.activeTab).
		Tab("forms", "課程 / Forms").
		Tab("words", "單字 (Words)").
		Tab("examples", "例句 / 語序").
		Tab("dialogue", "會話 (Dialogue)").
		Tab("grammar", "文法 (Grammar)").
		Tab("ime", "IME 測試 / 總覽").
		Gap(0).NoShrink().Fluid()

	pages := fluidui.Pages(s.activeTab).
		Page("forms", s.buildFormsTab()).
		Page("words", s.buildWordsTab()).
		Page("examples", s.buildExamplesTab()).
		Page("dialogue", s.buildDialogueTab()).
		Page("grammar", s.buildGrammarTab()).
		Page("ime", s.buildIMEReportTab()).
		Grow(1).MinWidth(fluidui.Px(0)).MinHeight(fluidui.Px(0)).Fluid()

	mainRow := fluidui.FlexRow(
		sidebar,
		fluidui.NewSeparator(),
		fluidui.FlexColumn(tabBar, pages).Gap(10).Grow(1).MinWidth(fluidui.Px(0)).MinHeight(fluidui.Px(0)).Padding(12),
	).Grow(1).MinHeight(fluidui.Px(0)).Fluid()

	footer := fluidui.FlexRow(
		fluidui.Text("").BindText(s.statusText).FontSize(12).Grow(1),
	).Padding(6, 12).NoShrink().Fluid()

	return fluidui.FlexColumn(
		toolbar,
		fluidui.NewSeparator().NoShrink(),
		mainRow,
		fluidui.NewSeparator().NoShrink(),
		footer,
	).Fill()
}

func (s *studio) buildFormsTab() fluidui.Element {
	verbBoxes := make([]fluidui.Element, 0, len(jpcourse.VerbForms))
	for _, f := range jpcourse.VerbForms {
		verbBoxes = append(verbBoxes, fluidui.FlexRow(
			fluidui.Checkbox().BindChecked(s.verbFormProps[f]),
			fluidui.Text(f).FontSize(13),
		).Gap(6).Align(fluidui.AlignCenter))
	}
	adjBoxes := make([]fluidui.Element, 0, len(jpcourse.AdjForms))
	for _, f := range jpcourse.AdjForms {
		adjBoxes = append(adjBoxes, fluidui.FlexRow(
			fluidui.Checkbox().BindChecked(s.adjFormProps[f]),
			fluidui.Text(f).FontSize(13),
		).Gap(6).Align(fluidui.AlignCenter))
	}

	return fluidui.ScrollArea(
		fluidui.FlexColumn(
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("Lesson #", fluidui.Input().Placeholder("1").BindValue(s.lessonNumber).Fluid())).Width(fluidui.Px(110)),
				fluidui.FlexColumn(labeledField("Lesson Title", fluidui.Input().Placeholder("休日の過ごし方").BindValue(s.lessonTitle).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			).Gap(10).Fluid(),
			fluidui.Card(
				fluidui.Text("verb_forms").Weight(600).FontSize(13),
				fluidui.FlexRow(verbBoxes...).Wrap(fluidui.Wrap).GapXY(10, 14).Fluid(),
			).Gap(8).Padding(12).Fluid(),
			fluidui.Card(
				fluidui.Text("adjective_forms").Weight(600).FontSize(13),
				fluidui.FlexRow(adjBoxes...).Wrap(fluidui.Wrap).GapXY(10, 14).Fluid(),
			).Gap(8).Padding(12).Fluid(),
			fluidui.Card(
				fluidui.Text("Lesson Summary & Diagnostics").Weight(600).FontSize(13),
				fluidui.Text("").BindText(s.lessonSummary).FontSize(13),
			).Gap(8).Padding(12).Fluid(),
		).Gap(12).Padding(4).Fluid(),
	).Grow(1).MinWidth(fluidui.Px(0)).MinHeight(fluidui.Px(0)).Fluid()
}

func (s *studio) buildWordsTab() fluidui.Element {
	left := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.Button("+ Word").Variant(fluidui.Secondary).OnClick(s.addWord),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.deleteWord),
		).Gap(6),
		fluidui.List(s.wordRows, renderCompactRow).Key(rowKey).Select(s.wordSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(310)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("ja (Written)", fluidui.Input().Placeholder("駅").BindValue(s.wordJA).Fluid()),
		labeledField("kana (Reading)", fluidui.Input().Placeholder("えき").BindValue(s.wordKana).Fluid()),
		labeledField("zh (Gloss / Meaning)", fluidui.Input().Placeholder("車站").BindValue(s.wordZH).Fluid()),
		labeledField("pos (Part of Speech)", fluidui.Input().Placeholder("名詞").BindValue(s.wordPOS).Fluid()),
		fluidui.Card(
			fluidui.FlexRow(
				fluidui.Text("Live Word Check").Weight(600).FontSize(13).Grow(1),
				fluidui.Button("試聽單字 (VOICEVOX)").Variant(fluidui.Outline).Do(s.previewActiveWord),
			).Gap(8).Align(fluidui.AlignCenter).Fluid(),
			fluidui.Text("").BindText(s.wordHint).FontSize(13),
		).Gap(6).Padding(12).Fluid(),
	).Grow(1).MinWidth(fluidui.Px(0)).Gap(10)

	return fluidui.FlexRow(left, fluidui.NewSeparator(), right).Gap(12).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func (s *studio) buildExamplesTab() fluidui.Element {
	left := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.Button("+ Example").Variant(fluidui.Secondary).OnClick(s.addExample),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.deleteExample),
		).Gap(6),
		fluidui.List(s.exampleRows, renderCompactRow).Key(rowKey).Select(s.exampleSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(360)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("ja (Sentence)", fluidui.Textarea().Placeholder("私は駅で切符を買います。").BindValue(s.exampleJA).Height(fluidui.Px(90)).Fluid()),
		labeledField("zh (Translation)", fluidui.Textarea().Placeholder("我在車站買車票。").BindValue(s.exampleZH).Height(fluidui.Px(90)).Fluid()),
		fluidui.Card(
			fluidui.FlexRow(
				fluidui.Text("Live OrderChunks Preview (3-7 chunks)").Weight(600).FontSize(13).Grow(1),
				fluidui.Button("試聽例句 (VOICEVOX)").Variant(fluidui.Outline).Do(s.previewActiveExample),
			).Gap(8).Align(fluidui.AlignCenter).Fluid(),
			fluidui.Text("").BindText(s.orderPreview).FontSize(13),
		).Gap(6).Padding(12).Fluid(),
	).Grow(1).MinWidth(fluidui.Px(0)).Gap(10)

	return fluidui.FlexRow(left, fluidui.NewSeparator(), right).Gap(12).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func (s *studio) buildDialogueTab() fluidui.Element {
	left := fluidui.FlexColumn(
		fluidui.FlexRow(
			fluidui.Button("+ Line").Variant(fluidui.Secondary).OnClick(s.addDialogueLine),
			fluidui.Button("Up").Variant(fluidui.Outline).OnClick(func() { s.moveDialogueLine(-1) }),
			fluidui.Button("Down").Variant(fluidui.Outline).OnClick(func() { s.moveDialogueLine(1) }),
			fluidui.Button("Del").Variant(fluidui.Destructive).OnClick(s.deleteDialogueLine),
		).Gap(6),
		fluidui.List(s.dialogueRows, renderCompactRow).Key(rowKey).Select(s.dialogueSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(360)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("speaker", fluidui.Input().Placeholder("佐藤").BindValue(s.dialogueSpeaker).Fluid()),
		labeledField("ja (Line)", fluidui.Textarea().Placeholder("すみません、駅はどこですか。").BindValue(s.dialogueJA).Height(fluidui.Px(90)).Fluid()),
		labeledField("zh (Translation)", fluidui.Textarea().Placeholder("不好意思，車站在哪裡？").BindValue(s.dialogueZH).Height(fluidui.Px(90)).Fluid()),
		fluidui.Card(
			fluidui.FlexRow(
				fluidui.Text("Dialogue Summary").Weight(600).FontSize(13).Grow(1),
				fluidui.Button("試聽台詞 (VOICEVOX)").Variant(fluidui.Outline).Do(s.previewActiveDialogue),
			).Gap(8).Align(fluidui.AlignCenter).Fluid(),
			fluidui.Text("").BindText(s.dialogueSummary).FontSize(13),
		).Gap(6).Padding(12).Fluid(),
	).Grow(1).MinWidth(fluidui.Px(0)).Gap(10)

	return fluidui.FlexRow(left, fluidui.NewSeparator(), right).Gap(12).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func (s *studio) buildGrammarTab() fluidui.Element {
	left := fluidui.FlexColumn(
		labeledField("Grammar Book Title", fluidui.Input().Placeholder("Must match course book").BindValue(s.grammarBook).Fluid()),
		fluidui.FlexRow(
			fluidui.Button("+ Point").Variant(fluidui.Secondary).OnClick(s.addGrammarPoint),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.deleteGrammarPoint),
		).Gap(6),
		fluidui.List(s.grammarRows, renderCompactRow).Key(rowKey).Select(s.grammarSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(290)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.ScrollArea(
		fluidui.FlexColumn(
			labeledField("key (progress key — do not rename after learners use it)", fluidui.Input().Placeholder("book-l01-topic-wa").BindValue(s.grammarKey).Fluid()),
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("title", fluidui.Input().BindValue(s.grammarTitle).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
				fluidui.FlexColumn(labeledField("pattern", fluidui.Input().BindValue(s.grammarPattern).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			).Gap(8).Fluid(),
			labeledField("note", fluidui.Textarea().BindValue(s.grammarNote).Height(fluidui.Px(72)).Fluid()),
			labeledField("blanks (one regex per line; first capture group becomes the blank)", fluidui.Textarea().BindValue(s.grammarBlanks).Height(fluidui.Px(82)).Fluid().WithFontFamily(fluidui.MonospaceFont)),
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("options (one per line)", fluidui.Textarea().BindValue(s.grammarOptions).Height(fluidui.Px(86)).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
				fluidui.FlexColumn(labeledField("alike groups (one group per line, comma-separated)", fluidui.Textarea().BindValue(s.grammarAlike).Height(fluidui.Px(86)).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			).Gap(8).Fluid(),
			fluidui.Card(
				fluidui.Text("Live Grammar Compile & Blank Preview").Weight(600).FontSize(13),
				fluidui.Text("").BindText(s.grammarPreview).FontSize(12),
			).Gap(6).Padding(12).Fluid(),
		).Gap(8).Padding(4).Fluid(),
	).Grow(1).MinWidth(fluidui.Px(0)).MinHeight(fluidui.Px(0)).Fluid()

	return fluidui.FlexRow(left, fluidui.NewSeparator(), right).Gap(12).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func (s *studio) buildIMEReportTab() fluidui.Element {
	return fluidui.FlexColumn(
		fluidui.Card(
			fluidui.Text("IME Scratchpad (Wayland / fcitx5 新酷音 & Anthy)").Weight(600).FontSize(13),
			fluidui.Text("Test preedit underline, candidate window anchor, Enter commit, Backspace, cursor alignment, and mixed CJK/ASCII copy-paste.").FontSize(12),
			labeledField("Single-line Input", fluidui.Input().Placeholder("試著輸入：繁體中文 / にほんご / 駅で切符を買います。").BindValue(s.imeSingle).Fluid()),
			labeledField("Multi-line Textarea", fluidui.Textarea().Placeholder("多行輸入測試區...\n可貼上整段中日文 JSON 測試游標與選字反白。").BindValue(s.imeMulti).Height(fluidui.Px(110)).Fluid()),
			fluidui.Text("").BindText(s.imeReport).FontSize(12),
		).Gap(8).Padding(12).Fluid(),
		fluidui.Text("Book Diagnostics").Weight(600).FontSize(13),
		fluidui.List(s.diagRows, renderCompactRow).Key(rowKey).Grow(1).MinHeight(fluidui.Px(0)),
	).Gap(10).Grow(1).MinHeight(fluidui.Px(0)).Fluid()
}

func labeledField(label string, control fluidui.Element) fluidui.Element {
	return fluidui.FlexColumn(
		fluidui.Text(label).FontSize(12).Weight(500),
		control,
	).Gap(4).Fluid()
}

func renderCompactRow(r listRow) fluidui.Element {
	return fluidui.FlexColumn(
		fluidui.Text(r.Title).FontSize(13).Weight(500),
		fluidui.Text(r.Meta).FontSize(11),
	).Gap(2).Padding(2, 0).Fluid()
}

func (s *studio) wireWatchers() {
	s.selectedBook.Watch(func(key string) {
		if s.isLoading() || key == "" {
			return
		}
		s.mu.Lock()
		changed := key != s.activeBookKey
		s.mu.Unlock()
		if !changed {
			return
		}
		go s.switchFolderBook(key)
	})
	s.bookTitle.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Book.Book = v
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.bookSeries.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Book.Series = v
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.bookVolume.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		n := 0
		if t := strings.TrimSpace(v); t != "" {
			parsed, err := strconv.Atoi(t)
			if err != nil {
				s.statusText.Set("Invalid volume number: " + t)
				return
			}
			n = parsed
		}
		s.mu.Lock()
		s.ws.Book.Volume = n
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})

	s.lessonSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeLessonIdx || r.Index < 0 || r.Index >= len(s.ws.Book.Lessons) {
			s.mu.Unlock()
			return
		}
		s.activeLessonIdx = r.Index
		s.activeWordIdx = 0
		s.activeExampleIdx = 0
		s.activeDialogueIdx = 0
		s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
		s.mu.Unlock()
		s.syncActiveLesson()
	})

	s.lessonNumber.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return
		}
		s.mu.Lock()
		if l := s.activeLessonLocked(); l != nil {
			l.Lesson = parsed
			s.ws.DirtyCourse = true
		}
		s.mu.Unlock()
		s.refreshReports()
	})
	s.lessonTitle.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		if l := s.activeLessonLocked(); l != nil {
			l.Title = v
			s.ws.DirtyCourse = true
		}
		s.mu.Unlock()
		s.refreshReports()
	})
	for _, f := range jpcourse.VerbForms {
		form := f
		s.verbFormProps[form].Watch(func(checked bool) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if l := s.activeLessonLocked(); l != nil && contains(l.VerbForms, form) != checked {
				s.ws.ToggleVerbForm(s.activeLessonIdx, form)
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	for _, f := range jpcourse.AdjForms {
		form := f
		s.adjFormProps[form].Watch(func(checked bool) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if l := s.activeLessonLocked(); l != nil && contains(l.AdjectiveForms, form) != checked {
				s.ws.ToggleAdjForm(s.activeLessonIdx, form)
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}

	s.wordSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeWordIdx {
			s.mu.Unlock()
			return
		}
		s.activeWordIdx = r.Index
		s.mu.Unlock()
		s.syncActiveWord()
	})
	watchWord := func(prop *fluidui.Property[string], apply func(*course.FileWord, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if w := s.activeWordLocked(); w != nil {
				apply(w, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchWord(s.wordJA, func(w *course.FileWord, v string) { w.Target = v })
	watchWord(s.wordKana, func(w *course.FileWord, v string) { w.Reading = v })
	watchWord(s.wordZH, func(w *course.FileWord, v string) { w.Meaning = v })
	watchWord(s.wordPOS, func(w *course.FileWord, v string) { w.POS = v })

	s.exampleSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeExampleIdx {
			s.mu.Unlock()
			return
		}
		s.activeExampleIdx = r.Index
		s.mu.Unlock()
		s.syncActiveExample()
	})
	watchExample := func(prop *fluidui.Property[string], apply func(*course.FileExample, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if e := s.activeExampleLocked(); e != nil {
				apply(e, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchExample(s.exampleJA, func(e *course.FileExample, v string) { e.Target = v })
	watchExample(s.exampleZH, func(e *course.FileExample, v string) { e.Meaning = v })

	s.dialogueSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeDialogueIdx {
			s.mu.Unlock()
			return
		}
		s.activeDialogueIdx = r.Index
		s.mu.Unlock()
		s.syncActiveDialogue()
	})
	watchDialogue := func(prop *fluidui.Property[string], apply func(*course.FileLine, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if d := s.activeDialogueLocked(); d != nil {
				apply(d, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchDialogue(s.dialogueSpeaker, func(d *course.FileLine, v string) { d.Speaker = v })
	watchDialogue(s.dialogueJA, func(d *course.FileLine, v string) { d.Target = v })
	watchDialogue(s.dialogueZH, func(d *course.FileLine, v string) { d.Meaning = v })

	s.grammarBook.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Grammar.Book = v
		s.ws.DirtyGrammar = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.grammarSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeGrammarIdx {
			s.mu.Unlock()
			return
		}
		s.activeGrammarIdx = r.Index
		s.mu.Unlock()
		s.syncActiveGrammar()
	})
	watchGrammar := func(prop *fluidui.Property[string], apply func(*course.GrammarPointDef, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if p := s.activeGrammarLocked(); p != nil {
				apply(p, v)
				s.ws.DirtyGrammar = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchGrammar(s.grammarKey, func(p *course.GrammarPointDef, v string) { p.Key = v })
	watchGrammar(s.grammarTitle, func(p *course.GrammarPointDef, v string) { p.Title = v })
	watchGrammar(s.grammarPattern, func(p *course.GrammarPointDef, v string) { p.Pattern = v })
	watchGrammar(s.grammarNote, func(p *course.GrammarPointDef, v string) { p.Note = v })
	watchGrammar(s.grammarBlanks, func(p *course.GrammarPointDef, v string) { p.Blanks = splitLines(v) })
	watchGrammar(s.grammarOptions, func(p *course.GrammarPointDef, v string) { p.Options = splitLines(v) })
	watchGrammar(s.grammarAlike, func(p *course.GrammarPointDef, v string) { p.Alike = parseAlikeGroups(v) })

	s.imeSingle.Watch(func(string) { s.updateIMEReport() })
	s.imeMulti.Watch(func(string) { s.updateIMEReport() })
}

func (s *studio) isLoading() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loading
}

func (s *studio) setLoading(v bool) {
	s.mu.Lock()
	s.loading = v
	s.mu.Unlock()
}

func (s *studio) activeLessonLocked() *course.FileLesson {
	if s.activeLessonIdx < 0 || s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		return nil
	}
	return &s.ws.Book.Lessons[s.activeLessonIdx]
}

func (s *studio) activeWordLocked() *course.FileWord {
	l := s.activeLessonLocked()
	if l == nil || s.activeWordIdx < 0 || s.activeWordIdx >= len(l.Words) {
		return nil
	}
	return &l.Words[s.activeWordIdx]
}

func (s *studio) activeExampleLocked() *course.FileExample {
	l := s.activeLessonLocked()
	if l == nil || s.activeExampleIdx < 0 || s.activeExampleIdx >= len(l.Examples) {
		return nil
	}
	return &l.Examples[s.activeExampleIdx]
}

func (s *studio) activeDialogueLocked() *course.FileLine {
	l := s.activeLessonLocked()
	if l == nil || s.activeDialogueIdx < 0 || s.activeDialogueIdx >= len(l.Dialogue) {
		return nil
	}
	return &l.Dialogue[s.activeDialogueIdx]
}

func (s *studio) activeGrammarLocked() *course.GrammarPointDef {
	if s.activeGrammarIdx < 0 || s.activeGrammarIdx >= len(s.ws.Grammar.Points) {
		return nil
	}
	return &s.ws.Grammar.Points[s.activeGrammarIdx]
}

func (s *studio) firstGrammarIndexForActiveLessonLocked() int {
	l := s.activeLessonLocked()
	if l == nil {
		return -1
	}
	for i, p := range s.ws.Grammar.Points {
		if p.Lesson == l.Lesson {
			return i
		}
	}
	return -1
}

func (s *studio) syncAllFromWorkspace() {
	s.setLoading(true)
	s.mu.Lock()
	bookTitle := s.ws.Book.Book
	bookSeries := s.ws.Book.Series
	bookVol := ""
	if s.ws.Book.Volume > 0 {
		bookVol = strconv.Itoa(s.ws.Book.Volume)
	}
	grammarBook := s.ws.Grammar.Book
	if len(s.ws.Book.Lessons) == 0 {
		s.activeLessonIdx = -1
	} else if s.activeLessonIdx < 0 || s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		s.activeLessonIdx = 0
	}
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()

	s.bookTitle.Set(bookTitle)
	s.bookSeries.Set(bookSeries)
	s.bookVolume.Set(bookVol)
	s.grammarBook.Set(grammarBook)
	s.setLoading(false)
	s.syncActiveLesson()
}

func (s *studio) syncActiveLesson() {
	s.setLoading(true)
	s.mu.Lock()
	var num, title string
	var verbSet, adjSet []string
	if l := s.activeLessonLocked(); l != nil {
		num = strconv.Itoa(l.Lesson)
		title = l.Title
		verbSet = append([]string(nil), l.VerbForms...)
		adjSet = append([]string(nil), l.AdjectiveForms...)
	}
	s.mu.Unlock()

	s.lessonNumber.Set(num)
	s.lessonTitle.Set(title)
	for _, f := range jpcourse.VerbForms {
		s.verbFormProps[f].Set(contains(verbSet, f))
	}
	for _, f := range jpcourse.AdjForms {
		s.adjFormProps[f].Set(contains(adjSet, f))
	}
	s.setLoading(false)

	s.syncActiveWord()
	s.syncActiveExample()
	s.syncActiveDialogue()
	s.syncActiveGrammar()
	s.refreshReports()
}

func (s *studio) syncActiveWord() {
	s.setLoading(true)
	s.mu.Lock()
	var ja, kana, zh, pos string
	if w := s.activeWordLocked(); w != nil {
		ja, kana, zh, pos = w.Target, w.Reading, w.Meaning, w.POS
	}
	s.mu.Unlock()
	s.wordJA.Set(ja)
	s.wordKana.Set(kana)
	s.wordZH.Set(zh)
	s.wordPOS.Set(pos)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveExample() {
	s.setLoading(true)
	s.mu.Lock()
	var ja, zh string
	if e := s.activeExampleLocked(); e != nil {
		ja, zh = e.Target, e.Meaning
	}
	s.mu.Unlock()
	s.exampleJA.Set(ja)
	s.exampleZH.Set(zh)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveDialogue() {
	s.setLoading(true)
	s.mu.Lock()
	var sp, ja, zh string
	if d := s.activeDialogueLocked(); d != nil {
		sp, ja, zh = d.Speaker, d.Target, d.Meaning
	}
	s.mu.Unlock()
	s.dialogueSpeaker.Set(sp)
	s.dialogueJA.Set(ja)
	s.dialogueZH.Set(zh)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveGrammar() {
	s.setLoading(true)
	s.mu.Lock()
	var key, title, pattern, note, blanks, options, alike string
	if p := s.activeGrammarLocked(); p != nil {
		key, title, pattern, note = p.Key, p.Title, p.Pattern, p.Note
		blanks = strings.Join(p.Blanks, "\n")
		options = strings.Join(p.Options, "\n")
		alike = formatAlikeGroups(p.Alike)
	}
	s.mu.Unlock()
	s.grammarKey.Set(key)
	s.grammarTitle.Set(title)
	s.grammarPattern.Set(pattern)
	s.grammarNote.Set(note)
	s.grammarBlanks.Set(blanks)
	s.grammarOptions.Set(options)
	s.grammarAlike.Set(alike)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) refreshReports() {
	s.mu.Lock()
	book := s.ws.Book
	grammar := s.ws.Grammar
	coursePath := s.ws.CoursePath
	grammarPath := s.ws.GrammarPath
	dirtyC := s.ws.DirtyCourse
	dirtyG := s.ws.DirtyGrammar
	lIdx := s.activeLessonIdx
	wIdx := s.activeWordIdx
	eIdx := s.activeExampleIdx
	dIdx := s.activeDialogueIdx
	gIdx := s.activeGrammarIdx
	s.mu.Unlock()

	report := editor.Validate(book, grammar)
	if report.ErrorCount == 0 && report.WarningCount == 0 {
		s.summaryText.Set("OK (0 errors, 0 warnings)")
	} else {
		s.summaryText.Set(fmt.Sprintf("%d error(s), %d warning(s)", report.ErrorCount, report.WarningCount))
	}
	s.fileInfoText.Set(fmt.Sprintf("Course: %s%s | Grammar: %s%s",
		displayPath(coursePath, "unsaved sample"), dirtyStar(dirtyC),
		displayPath(grammarPath, "none"), dirtyStar(dirtyG)))
	s.updateWindowTitle()

	lessonRows := make([]listRow, 0, len(book.Lessons))
	var selectedLessonRow listRow
	for i, l := range book.Lessons {
		lr := report.Lessons[l.Lesson]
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
	grammarText := "Select or add a grammar point for this lesson."

	if lIdx >= 0 && lIdx < len(book.Lessons) {
		l := book.Lessons[lIdx]
		lr := report.Lessons[l.Lesson]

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
				vm := s.vocab.Lookup(w.Target, w.Reading)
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
					vm := s.vocab.Lookup(w.Target, w.Reading)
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
			if p.Lesson != l.Lesson {
				continue
			}
			var matchSummary string
			var foundReport *editor.GrammarPointReport
			for i := range lr.GrammarReports {
				if lr.GrammarReports[i].PointIndex == idx {
					foundReport = &lr.GrammarReports[i]
					break
				}
			}
			if foundReport != nil && foundReport.CompileError != "" {
				matchSummary = "COMPILE ERROR"
			} else if foundReport != nil {
				matchSummary = fmt.Sprintf("matches: %d | issues: %d", len(foundReport.Matches), len(foundReport.Issues))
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
				if foundReport != nil {
					grammarText = formatGrammarReport(*foundReport)
				}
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
	if selectedGrammarRow.Key != "" {
		s.grammarSelect.Set(selectedGrammarRow)
	}
	s.setLoading(false)

	s.lessonSummary.Set(lessonSummary)
	s.wordHint.Set(wordHint)
	s.orderPreview.Set(orderText)
	s.dialogueSummary.Set(dialogueSummary)
	s.grammarPreview.Set(grammarText)
}

func (s *studio) updateIMEReport() {
	single := s.imeSingle.Get()
	multi := s.imeMulti.Get()
	s.mu.Lock()
	dict := jpcourse.FileOrderWords(s.ws.Book.Lessons)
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

func (s *studio) resetToSampleAction() error {
	if !s.confirmDiscardIfDirty(true, true) {
		return nil
	}
	s.mu.Lock()
	s.ws = editor.NewTemplateWorkspace()
	s.folderBooks = nil
	s.folderDir = ""
	s.activeBookKey = ""
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	s.statusText.Set("Loaded original synthetic sample workspace (in memory).")
	return nil
}

func (s *studio) syncFolderOptions() {
	s.mu.Lock()
	slots := append([]editor.BookSlot(nil), s.folderBooks...)
	activeKey := s.activeBookKey
	s.mu.Unlock()

	opts := make([]fluidui.SelectOption, 0, len(slots))
	for _, slot := range slots {
		opts = append(opts, fluidui.SelectOption{Value: slot.Key, Label: slot.Label})
	}
	s.setLoading(true)
	s.hasFolderBooks.Set(len(opts) > 0)
	s.bookOptions.Set(opts)
	s.selectedBook.Set(activeKey)
	s.setLoading(false)
}

func (s *studio) updateWindowTitle() {
	if s.win == nil {
		return
	}
	s.mu.Lock()
	book := s.ws.Book.Book
	dirty := s.ws.DirtyCourse || s.ws.DirtyGrammar
	s.mu.Unlock()
	title := windowTitleBase
	if strings.TrimSpace(book) != "" {
		title = book
		if dirty {
			title += "*"
		}
		title += " — " + windowTitleBase
	}
	s.win.SetTitle(title)
}

func (s *studio) confirmDiscardIfDirty(checkCourse, checkGrammar bool) bool {
	s.mu.Lock()
	dc := checkCourse && s.ws.DirtyCourse
	dg := checkGrammar && s.ws.DirtyGrammar
	s.mu.Unlock()
	if !dc && !dg {
		return true
	}
	what := "course and grammar"
	if dc && !dg {
		what = "course"
	} else if !dc && dg {
		what = "grammar"
	}
	ch := make(chan bool, 1)
	dlg := s.app.Dialog.Question().
		SetTitle("Unsaved Changes").
		SetMessage(fmt.Sprintf("Discard unsaved %s changes?", what))
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	discardBtn := dlg.AddButton("Discard").OnClick(func() { ch <- true })
	cancelBtn := dlg.AddButton("Cancel").OnClick(func() { ch <- false })
	dlg.SetCancelButton(cancelBtn)
	dlg.SetDefaultButton(cancelBtn)
	_ = discardBtn
	dlg.Show()
	return <-ch
}

func (s *studio) switchFolderBook(key string) {
	s.mu.Lock()
	prevKey := s.activeBookKey
	var target *editor.BookSlot
	for i := range s.folderBooks {
		if s.folderBooks[i].Key == key {
			cp := s.folderBooks[i]
			target = &cp
			break
		}
	}
	s.mu.Unlock()
	if target == nil {
		return
	}
	if !s.confirmDiscardIfDirty(true, true) {
		s.setLoading(true)
		s.selectedBook.Set(prevKey)
		s.setLoading(false)
		return
	}
	ws, err := loadInitialWorkspace(target.CoursePath, target.GrammarPath)
	if err != nil {
		s.statusText.Set("Open book failed: " + err.Error())
		s.setLoading(true)
		s.selectedBook.Set(prevKey)
		s.setLoading(false)
		return
	}
	s.mu.Lock()
	s.ws = ws
	s.activeBookKey = target.Key
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncAllFromWorkspace()
	s.statusText.Set("Opened book: " + target.Label)
}

func (s *studio) openFolderDialog() error {
	if !s.confirmDiscardIfDirty(true, true) {
		return nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Course Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false)
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	dir, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open folder failed: " + err.Error())
		return nil
	}
	if dir == "" {
		return nil
	}
	slots, err := editor.ScanCourseDir(dir)
	if err != nil {
		s.statusText.Set("Scan folder failed: " + err.Error())
		return nil
	}
	ws, err := loadInitialWorkspace(slots[0].CoursePath, slots[0].GrammarPath)
	if err != nil {
		s.statusText.Set("Load first book failed: " + err.Error())
		return nil
	}
	s.mu.Lock()
	s.folderDir = dir
	s.folderBooks = slots
	s.activeBookKey = slots[0].Key
	s.ws = ws
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	s.statusText.Set(fmt.Sprintf("Opened folder: %s (%d book(s))", dir, len(slots)))
	return nil
}

func (s *studio) saveAllShortcut() {
	_ = s.saveAllAction()
}

func (s *studio) saveAllAction() error {
	s.mu.Lock()
	dc := s.ws.DirtyCourse
	dg := s.ws.DirtyGrammar
	hasGrammar := len(s.ws.Grammar.Points) > 0
	cPath := s.ws.CoursePath
	gPath := s.ws.GrammarPath
	s.mu.Unlock()

	saveCourse := dc || (!dg && cPath == "")
	saveGrammar := dg || (hasGrammar && gPath == "" && saveCourse)
	if !saveCourse && !saveGrammar {
		s.statusText.Set("No unsaved changes.")
		return nil
	}

	var saved []string
	if saveCourse {
		name, ok, err := s.saveCourseFile()
		if err != nil {
			s.statusText.Set("Save course failed: " + err.Error())
			return nil
		}
		if ok {
			saved = append(saved, name)
		}
	}
	if saveGrammar {
		name, ok, err := s.saveGrammarFile()
		if err != nil {
			s.statusText.Set("Save grammar failed: " + err.Error())
			return nil
		}
		if ok {
			saved = append(saved, name)
		}
	}
	if len(saved) > 0 {
		s.statusText.Set("Saved " + strings.Join(saved, " & "))
	}
	return nil
}

func (s *studio) saveCourseFile() (string, bool, error) {
	s.mu.Lock()
	path := s.ws.CoursePath
	book := s.ws.Book
	s.mu.Unlock()
	if path == "" {
		dlg := s.app.Dialog.SaveFile().
			SetFilename("course.json").
			AddFilter("JSON (*.json)", "*.json")
		if s.win != nil {
			dlg.AttachToWindow(s.win)
		}
		chosen, err := dlg.PromptForSingleSelection()
		if err != nil || chosen == "" {
			return "", false, err
		}
		path = chosen
	}
	if err := editor.SaveCourseFile(path, book); err != nil {
		return "", false, err
	}
	s.mu.Lock()
	s.ws.CoursePath = path
	s.ws.DirtyCourse = false
	s.mu.Unlock()
	s.refreshReports()
	return filepath.Base(path), true, nil
}

func (s *studio) saveGrammarFile() (string, bool, error) {
	s.mu.Lock()
	path := s.ws.GrammarPath
	g := s.ws.Grammar
	s.mu.Unlock()
	if path == "" {
		dlg := s.app.Dialog.SaveFile().
			SetFilename("grammar.json").
			AddFilter("JSON (*.json)", "*.json")
		if s.win != nil {
			dlg.AttachToWindow(s.win)
		}
		chosen, err := dlg.PromptForSingleSelection()
		if err != nil || chosen == "" {
			return "", false, err
		}
		path = chosen
	}
	if err := editor.SaveGrammarFile(path, g); err != nil {
		return "", false, err
	}
	s.mu.Lock()
	s.ws.GrammarPath = path
	s.ws.DirtyGrammar = false
	s.mu.Unlock()
	s.refreshReports()
	return filepath.Base(path), true, nil
}

func (s *studio) previewActiveWord() error {
	s.mu.Lock()
	var text string
	if w := s.activeWordLocked(); w != nil {
		text = strings.TrimSpace(w.Reading)
		if text == "" {
			text = strings.TrimSpace(w.Target)
		}
	}
	s.mu.Unlock()
	return s.previewSpeech("word", text)
}

func (s *studio) previewActiveExample() error {
	s.mu.Lock()
	var text string
	if e := s.activeExampleLocked(); e != nil {
		text = strings.TrimSpace(e.Target)
	}
	s.mu.Unlock()
	return s.previewSpeech("example", text)
}

func (s *studio) previewActiveDialogue() error {
	s.mu.Lock()
	var text string
	if d := s.activeDialogueLocked(); d != nil {
		text = strings.TrimSpace(d.Target)
	}
	s.mu.Unlock()
	return s.previewSpeech("dialogue", text)
}

func (s *studio) previewSpeech(label, text string) error {
	if text == "" {
		s.statusText.Set("Nothing to preview for " + label + ".")
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Synthesizing %s: %s", label, text))
	wav, err := s.tts.Synthesize(context.Background(), text)
	if err != nil {
		s.statusText.Set("TTS failed: " + err.Error())
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Playing %s: %s", label, text))
	if err := s.player.PlayWAV(context.Background(), wav); err != nil {
		s.statusText.Set("Playback failed: " + err.Error())
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Played %s: %s", label, text))
	return nil
}

func (s *studio) addLesson() {
	s.mu.Lock()
	idx := s.ws.AddLesson()
	s.activeLessonIdx = idx
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = -1
	s.mu.Unlock()
	s.syncActiveLesson()
	s.statusText.Set("Added lesson.")
}

func (s *studio) deleteLesson() {
	s.mu.Lock()
	if !s.ws.DeleteLesson(s.activeLessonIdx) {
		s.mu.Unlock()
		return
	}
	if s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		s.activeLessonIdx = len(s.ws.Book.Lessons) - 1
	}
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()
	s.syncActiveLesson()
	s.statusText.Set("Deleted lesson.")
}

func (s *studio) addWord() {
	s.mu.Lock()
	idx := s.ws.AddWord(s.activeLessonIdx)
	if idx >= 0 {
		s.activeWordIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveWord()
}

func (s *studio) deleteWord() {
	s.mu.Lock()
	if s.ws.DeleteWord(s.activeLessonIdx, s.activeWordIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeWordIdx >= len(l.Words) {
			s.activeWordIdx = max(0, len(l.Words)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveWord()
}

func (s *studio) addExample() {
	s.mu.Lock()
	idx := s.ws.AddExample(s.activeLessonIdx)
	if idx >= 0 {
		s.activeExampleIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveExample()
}

func (s *studio) deleteExample() {
	s.mu.Lock()
	if s.ws.DeleteExample(s.activeLessonIdx, s.activeExampleIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeExampleIdx >= len(l.Examples) {
			s.activeExampleIdx = max(0, len(l.Examples)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveExample()
}

func (s *studio) addDialogueLine() {
	s.mu.Lock()
	idx := s.ws.AddDialogueLine(s.activeLessonIdx)
	if idx >= 0 {
		s.activeDialogueIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) deleteDialogueLine() {
	s.mu.Lock()
	if s.ws.DeleteDialogueLine(s.activeLessonIdx, s.activeDialogueIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeDialogueIdx >= len(l.Dialogue) {
			s.activeDialogueIdx = max(0, len(l.Dialogue)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) moveDialogueLine(delta int) {
	s.mu.Lock()
	if idx, ok := s.ws.MoveDialogueLine(s.activeLessonIdx, s.activeDialogueIdx, delta); ok {
		s.activeDialogueIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) addGrammarPoint() {
	s.mu.Lock()
	l := s.activeLessonLocked()
	if l == nil {
		s.mu.Unlock()
		return
	}
	idx := s.ws.AddGrammarPoint(l.Lesson)
	s.activeGrammarIdx = idx
	gBook := s.ws.Grammar.Book
	s.mu.Unlock()
	s.setLoading(true)
	s.grammarBook.Set(gBook)
	s.setLoading(false)
	s.syncActiveGrammar()
}

func (s *studio) deleteGrammarPoint() {
	s.mu.Lock()
	if s.ws.DeleteGrammarPoint(s.activeGrammarIdx) {
		s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	}
	s.mu.Unlock()
	s.syncActiveGrammar()
}

func (s *studio) openCourseDialog() error {
	if !s.confirmDiscardIfDirty(true, false) {
		return nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Course File").
		AddFilter("Course files (*.json;*.csv;*.tsv)", "*.json;*.csv;*.tsv")
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open course failed: " + err.Error())
		return nil
	}
	if path == "" {
		return nil
	}
	book, err := editor.LoadCourseFile(path)
	if err != nil {
		s.statusText.Set("Parse course failed: " + err.Error())
		return nil
	}
	s.mu.Lock()
	s.ws.CoursePath = path
	s.ws.Book = book
	s.ws.DirtyCourse = false
	s.activeBookKey = path
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncAllFromWorkspace()
	s.statusText.Set("Opened course: " + path)
	return nil
}

func (s *studio) openGrammarDialog() error {
	if !s.confirmDiscardIfDirty(false, true) {
		return nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Grammar JSON").
		AddFilter("JSON (*.json)", "*.json")
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open grammar failed: " + err.Error())
		return nil
	}
	if path == "" {
		return nil
	}
	g, err := editor.LoadGrammarFile(path)
	if err != nil {
		s.statusText.Set("Parse grammar failed: " + err.Error())
		return nil
	}
	s.mu.Lock()
	s.ws.GrammarPath = path
	s.ws.Grammar = g
	s.ws.DirtyGrammar = false
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()
	s.setLoading(true)
	s.grammarBook.Set(g.Book)
	s.setLoading(false)
	s.syncActiveGrammar()
	s.statusText.Set("Opened grammar: " + path)
	return nil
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
