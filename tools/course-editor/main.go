package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

const (
	windowTitleBase = "Nihon-go FSRS Course Studio (FluidUI Preview)"
	minWindowWidth  = 1200
	minWindowHeight = 640
)

var defaultCJKFontCandidates = []string{
	"/usr/share/fonts/truetype/SourceHanSansTW-Regular.otf",
	"/usr/share/fonts/truetype/NotoSansCJKtc-VF.otf",
	"/usr/share/fonts/truetype/SourceHanSansTW-Light.otf",
	"/usr/share/fonts/truetype/wqy-zenhei.ttc",
}

func main() {
	dirPath := flag.String("dir", "", "path to course repository or folder (scans courses/ and grammar/ subdirs when present)")
	coursePath := flag.String("course", "", "path to course JSON, CSV or TSV file to open")
	grammarPath := flag.String("grammar", "", "path to grammar JSON file to open")
	dataDir := flag.String("data-dir", "", "optional Data Pack directory containing words.json for word-match previews")
	voicevoxURL := flag.String("voicevox", editor.DefaultVoicevoxEndpoint, "VOICEVOX / VOICEVOX Nemo HTTP endpoint for audio previews")
	speakerID := flag.Int("speaker", editor.DefaultVoicevoxSpeaker, "VOICEVOX / VOICEVOX Nemo speaker ID for audio previews")
	fontPath := flag.String("font", "", "path to custom TTF/OTF font file for CJK rendering")
	systemFont := flag.Bool("system-font", false, "use FluidUI's default Inter face with system-font fallback instead of auto-loading a CJK primary face")
	themeName := flag.String("theme", "dark", "initial theme: dark or light")
	checkOnly := flag.Bool("check", false, "validate files and print report without opening a GUI window")
	flag.Parse()

	vocab, err := editor.LoadVocabDir(*dataDir)
	if err != nil {
		log.Fatal(err)
	}

	if *checkOnly {
		if *dirPath != "" {
			os.Exit(runFolderCheck(*dirPath, vocab))
		}
		ws, err := loadInitialWorkspace(*coursePath, *grammarPath)
		if err != nil {
			log.Fatal(err)
		}
		report := editor.Validate(ws.Book, ws.Grammar, vocab)
		printCheckReport(ws, report, vocab)
		if report.ErrorCount > 0 {
			os.Exit(1)
		}
		return
	}

	var folder editor.Folder
	var scanErr error
	var ws *editor.Workspace
	if *dirPath != "" {
		slots, err := editor.ScanCourseDir(*dirPath)
		scanErr = err
		if len(slots) == 0 {
			log.Fatal(err)
		}
		if err != nil {
			log.Print(err)
		}
		folder = editor.Folder{Dir: *dirPath, Books: slots, Active: slots[0].Key}
		ws, err = loadInitialWorkspace(slots[0].CoursePath, slots[0].GrammarPath)
		if err != nil {
			log.Fatal(err)
		}
	} else {
		ws, err = loadInitialWorkspace(*coursePath, *grammarPath)
		if err != nil {
			log.Fatal(err)
		}
	}

	fontData, fontLabel, err := resolveFont(*fontPath, *systemFont)
	if err != nil {
		log.Fatal(err)
	}
	if fontLabel != "" {
		log.Printf("font: %s", fontLabel)
	}
	if vocab != nil {
		log.Printf("vocab data pack: %d entries from %s", vocab.Count(), *dataDir)
	}

	dark := !strings.EqualFold(strings.TrimSpace(*themeName), "light")
	family := flexokiFamily()
	initialTheme := family.Light
	if dark {
		initialTheme = family.Dark
	}

	var s *studio
	app := application.New(application.Options{
		Name:                        "nihon-go-course-editor",
		ShouldQuit:                  func() bool { return s == nil || s.shouldQuit() },
		DisableDefaultSignalHandler: true,
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	tts := &editor.TTSClient{Endpoint: *voicevoxURL, Speaker: *speakerID}
	s = newStudio(app, editor.NewSession(ws, vocab, folder), family, dark, fontLabel, tts, draftStore())
	status := s.statusText.Get()
	if scanErr != nil {
		status = scanErr.Error()
	}
	s.opened(status, true)
	app.OnShutdown(func() { s.player.Stop() })
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		quitOnSignals(app.Quit)
	})

	win := app.Window.NewFluidUIWindow(application.FluidUIWindowOptions{
		Title:       windowTitleBase,
		Width:       1280,
		Height:      820,
		MinWidth:    minWindowWidth,
		MinHeight:   minWindowHeight,
		KeyBindings: keyBindings(s),
		Content: window.Content(
			s.buildUI,
			window.Theme(family),
			window.WithView(func(v *window.View) {
				v.OnSystemPreferences = func(fluidui.SystemPreferences) {}
				v.Theme = initialTheme
				if len(fontData) > 0 {
					v.FontData = fontData
				}
				s.view = v
			}),
		),
	})
	s.win = win
	win.RegisterHook(events.Common.WindowClosing, s.onWindowClosing)
	s.updateWindowTitle()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

func draftStore() *editor.DraftStore {
	dir, err := editor.DefaultDraftDir()
	if err != nil {
		log.Printf("drafts are off: %v", err)
		return nil
	}
	return &editor.DraftStore{Dir: dir}
}

func keyBindings(s *studio) map[string]func(application.Window) {
	bindings := map[string]func(application.Window){}
	for _, mod := range []string{"ctrl", "super"} {
		bindings[mod+"+s"] = func(application.Window) { go s.saveAllShortcut() }
		bindings[mod+"+z"] = func(application.Window) { s.undo() }
		bindings[mod+"+shift+z"] = func(application.Window) { s.redo() }
		bindings[mod+"+y"] = func(application.Window) { s.redo() }
	}
	return bindings
}

func runFolderCheck(dir string, vocab *editor.VocabCatalog) int {
	slots, err := editor.ScanCourseDir(dir)
	exitCode := 0
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		exitCode = 1
	}
	for i, slot := range slots {
		if i > 0 {
			fmt.Println()
		}
		ws, err := loadInitialWorkspace(slot.CoursePath, slot.GrammarPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ERROR loading %s: %v\n", slot.CoursePath, err)
			exitCode = 1
			continue
		}
		report := editor.Validate(ws.Book, ws.Grammar, vocab)
		printCheckReport(ws, report, vocab)
		if report.ErrorCount > 0 {
			exitCode = 1
		}
	}
	return exitCode
}

func loadInitialWorkspace(coursePath, grammarPath string) (*editor.Workspace, error) {
	if coursePath == "" && grammarPath == "" {
		return editor.NewTemplateWorkspace(), nil
	}
	ws := &editor.Workspace{}
	if coursePath != "" {
		if err := ws.OpenCourse(coursePath); err != nil {
			return nil, fmt.Errorf("load course %s: %w", coursePath, err)
		}
	}
	if grammarPath != "" {
		if err := ws.OpenGrammar(grammarPath); err != nil {
			return nil, fmt.Errorf("load grammar %s: %w", grammarPath, err)
		}
	}
	if ws.Grammar.Book == "" {
		ws.Grammar.Book = ws.Book.Book
	}
	return ws, nil
}

func resolveFont(explicit string, useSystemDefault bool) ([]byte, string, error) {
	if explicit != "" {
		data, err := os.ReadFile(explicit)
		if err != nil {
			return nil, "", fmt.Errorf("read font %s: %w", explicit, err)
		}
		return data, explicit, nil
	}
	if useSystemDefault {
		return nil, "Inter + system fallback", nil
	}
	for _, candidate := range defaultCJKFontCandidates {
		data, err := os.ReadFile(candidate)
		if err == nil {
			return data, candidate, nil
		}
	}
	return nil, "Inter + system fallback (no CJK candidate found)", nil
}

func printCheckReport(ws *editor.Workspace, report editor.BookReport, vocab *editor.VocabCatalog) {
	fmt.Printf("Book: %q (series=%q volume=%d lessons=%d)\n", ws.Book.Book, ws.Book.Series, ws.Book.Volume, len(ws.Book.Lessons))
	fmt.Printf("Grammar: %q (points=%d matches_book=%v)\n", ws.Grammar.Book, len(ws.Grammar.Points), report.BookTitleMatchesGrammar)
	for i, l := range ws.Book.Lessons {
		lr := report.Lessons[i]
		vocabSuffix := ""
		if vocab != nil {
			matched := 0
			for _, w := range l.Words {
				if vocab.Lookup(w).Matched {
					matched++
				}
			}
			vocabSuffix = fmt.Sprintf(" pack=%d own=%d", matched, len(l.Words)-matched)
		}
		fmt.Printf("  L%02d %s: words=%d (non_kana=%d%s) examples=%d (order=%d/%d) dialogue=%d (distinct=%d speakers=%d) grammar=%d\n",
			l.Lesson, l.Title,
			lr.WordCount, lr.NonPureKanaCount, vocabSuffix,
			lr.ExampleCount, lr.OrderPassed, lr.OrderTotal,
			lr.DialogueLines, lr.DialogueDistinct, lr.DialogueSpeakers,
			lr.GrammarCount,
		)
	}
	fmt.Printf("Summary: errors=%d warnings=%d\n", report.ErrorCount, report.WarningCount)
	for _, d := range report.Diagnostics {
		if d.Lesson > 0 {
			fmt.Printf("  [%s] L%02d %s: %s\n", strings.ToUpper(d.Severity), d.Lesson, d.Section, d.Message)
		} else {
			fmt.Printf("  [%s] %s: %s\n", strings.ToUpper(d.Severity), d.Section, d.Message)
		}
	}
}
