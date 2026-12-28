package main

import (
	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func (s *studio) buildUI() fluidui.Element {
	toolbar := fluidui.FlexRow(
		fluidui.Button("Open Folder").Variant(fluidui.Outline).Do(s.openFolderDialog),
		fluidui.Button("Open Course").Variant(fluidui.Outline).Do(s.openCourseDialog),
		fluidui.Button("Open Grammar").Variant(fluidui.Outline).Do(s.openGrammarDialog),
		fluidui.Button("Save (Ctrl+S)").Variant(fluidui.Default).Do(s.saveAllAction),
		fluidui.Button("Undo").Variant(fluidui.Outline).BindEnabled(s.canUndo).OnClick(s.undo),
		fluidui.Button("Redo").Variant(fluidui.Outline).BindEnabled(s.canRedo).OnClick(s.redo),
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
			fluidui.Button("+ Add").Variant(fluidui.Secondary).OnClick(s.session.AddLesson),
			fluidui.Button("Del").Variant(fluidui.Destructive).OnClick(s.deleteLesson),
		).Gap(6).Align(fluidui.AlignCenter).Fluid(),
		fluidui.List(s.lessonRows, renderCompactRow).Key(rowKey).Select(s.lessonSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(300)).NoShrink().MinHeight(fluidui.Px(0)).Gap(8).Padding(12)

	tabBar := fluidui.Tabs().
		BindValue(s.activeTab).
		Tab(string(editor.AreaLesson), "課程 / Forms").
		Tab(string(editor.AreaWords), "單字 (Words)").
		Tab(string(editor.AreaExamples), "例句 / 語序").
		Tab(string(editor.AreaDialogue), "會話 (Dialogue)").
		Tab(string(editor.AreaGrammar), "文法 (Grammar)").
		Tab("ime", "IME 測試 / 總覽").
		Gap(0).NoShrink().Fluid()

	pages := fluidui.Pages(s.activeTab).
		Page(string(editor.AreaLesson), s.buildFormsTab()).
		Page(string(editor.AreaWords), s.buildWordsTab()).
		Page(string(editor.AreaExamples), s.buildExamplesTab()).
		Page(string(editor.AreaDialogue), s.buildDialogueTab()).
		Page(string(editor.AreaGrammar), s.buildGrammarTab()).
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
			fluidui.Checkbox().BindChecked(s.verbForms[f]).BindEnabled(s.hasLesson),
			fluidui.Text(f).FontSize(13),
		).Gap(6).Align(fluidui.AlignCenter))
	}
	adjBoxes := make([]fluidui.Element, 0, len(jpcourse.AdjForms))
	for _, f := range jpcourse.AdjForms {
		adjBoxes = append(adjBoxes, fluidui.FlexRow(
			fluidui.Checkbox().BindChecked(s.adjForms[f]).BindEnabled(s.hasLesson),
			fluidui.Text(f).FontSize(13),
		).Gap(6).Align(fluidui.AlignCenter))
	}

	return fluidui.ScrollArea(
		fluidui.FlexColumn(
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("Lesson #", fluidui.Input().Placeholder("1").BindValue(s.lessonNumber).BindEnabled(s.hasLesson).Fluid())).Width(fluidui.Px(110)),
				fluidui.FlexColumn(labeledField("Lesson Title", fluidui.Input().Placeholder("休日の過ごし方").BindValue(s.lessonTitle).BindEnabled(s.hasLesson).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			).Gap(10).Fluid(),
			fluidui.Text("").BindText(s.lessonError).BindVisible(s.lessonInvalid).Tone(fluidui.ToneDestructive).FontSize(13),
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
			fluidui.Button("+ Word").Variant(fluidui.Secondary).OnClick(s.session.AddWord),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.session.DeleteWord),
		).Gap(6),
		fluidui.List(s.wordRows, renderCompactRow).Key(rowKey).Select(s.wordSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(310)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("ja (Written)", fluidui.Input().Placeholder("駅").BindValue(s.wordJA).BindEnabled(s.hasWord).Fluid()),
		labeledField("kana (Reading)", fluidui.Input().Placeholder("えき").BindValue(s.wordKana).BindEnabled(s.hasWord).Fluid()),
		labeledField("zh (Gloss / Meaning)", fluidui.Input().Placeholder("車站").BindValue(s.wordZH).BindEnabled(s.hasWord).Fluid()),
		labeledField("pos (Part of Speech)", fluidui.Input().Placeholder("名詞").BindValue(s.wordPOS).BindEnabled(s.hasWord).Fluid()),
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
			fluidui.Button("+ Example").Variant(fluidui.Secondary).OnClick(s.session.AddExample),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.session.DeleteExample),
		).Gap(6),
		fluidui.List(s.exampleRows, renderCompactRow).Key(rowKey).Select(s.exampleSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(360)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("ja (Sentence)", fluidui.Textarea().Placeholder("私は駅で切符を買います。").BindValue(s.exampleJA).BindEnabled(s.hasExample).Height(fluidui.Px(90)).Fluid()),
		labeledField("zh (Translation)", fluidui.Textarea().Placeholder("我在車站買車票。").BindValue(s.exampleZH).BindEnabled(s.hasExample).Height(fluidui.Px(90)).Fluid()),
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
			fluidui.Button("+ Line").Variant(fluidui.Secondary).OnClick(s.session.AddLine),
			fluidui.Button("Up").Variant(fluidui.Outline).OnClick(func() { s.session.MoveLine(-1) }),
			fluidui.Button("Down").Variant(fluidui.Outline).OnClick(func() { s.session.MoveLine(1) }),
			fluidui.Button("Del").Variant(fluidui.Destructive).OnClick(s.session.DeleteLine),
		).Gap(6),
		fluidui.List(s.dialogueRows, renderCompactRow).Key(rowKey).Select(s.dialogueSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(360)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.FlexColumn(
		labeledField("speaker", fluidui.Input().Placeholder("佐藤").BindValue(s.dialogueSpeaker).BindEnabled(s.hasDialogue).Fluid()),
		labeledField("ja (Line)", fluidui.Textarea().Placeholder("すみません、駅はどこですか。").BindValue(s.dialogueJA).BindEnabled(s.hasDialogue).Height(fluidui.Px(90)).Fluid()),
		labeledField("zh (Translation)", fluidui.Textarea().Placeholder("不好意思，車站在哪裡？").BindValue(s.dialogueZH).BindEnabled(s.hasDialogue).Height(fluidui.Px(90)).Fluid()),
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
			fluidui.Button("+ Point").Variant(fluidui.Secondary).OnClick(s.session.AddPoint),
			fluidui.Button("Delete").Variant(fluidui.Destructive).OnClick(s.session.DeletePoint),
		).Gap(6),
		fluidui.Button("Move Here").Variant(fluidui.Outline).BindVisible(s.pointCanMove).OnClick(s.session.MovePointHere),
		fluidui.List(s.grammarRows, renderCompactRow).Key(rowKey).Select(s.grammarSelect).Grow(1).MinHeight(fluidui.Px(0)),
	).Width(fluidui.Px(290)).Gap(8).MinHeight(fluidui.Px(0))

	right := fluidui.ScrollArea(
		fluidui.FlexColumn(
			labeledField("key (progress key — do not rename after learners use it)", fluidui.Input().Placeholder("book-l01-topic-wa").BindValue(s.grammarKey).BindEnabled(s.hasPoint).Fluid()),
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("title", fluidui.Input().BindValue(s.grammarTitle).BindEnabled(s.hasPoint).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
				fluidui.FlexColumn(labeledField("pattern", fluidui.Input().BindValue(s.grammarPattern).BindEnabled(s.hasPoint).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
			).Gap(8).Fluid(),
			labeledField("note", fluidui.Textarea().BindValue(s.grammarNote).BindEnabled(s.hasPoint).Height(fluidui.Px(72)).Fluid()),
			labeledField("blanks (one regex per line; first capture group becomes the blank)", fluidui.Textarea().BindValue(s.grammarBlanks).BindEnabled(s.hasPoint).Height(fluidui.Px(82)).Fluid().WithFontFamily(fluidui.MonospaceFont)),
			fluidui.FlexRow(
				fluidui.FlexColumn(labeledField("options (one per line)", fluidui.Textarea().BindValue(s.grammarOptions).BindEnabled(s.hasPoint).Height(fluidui.Px(86)).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
				fluidui.FlexColumn(labeledField("alike groups (one group per line, comma-separated)", fluidui.Textarea().BindValue(s.grammarAlike).BindEnabled(s.hasPoint).Height(fluidui.Px(86)).Fluid())).Grow(1).MinWidth(fluidui.Px(0)),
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
