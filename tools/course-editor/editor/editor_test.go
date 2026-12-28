package editor

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestNewTemplateWorkspaceIsValid(t *testing.T) {
	ws := NewTemplateWorkspace()
	report := Validate(ws.Book, ws.Grammar, nil)
	if report.ErrorCount != 0 || report.WarningCount != 0 {
		t.Fatalf("template diagnostics = %+v (errors=%d warnings=%d)", report.Diagnostics, report.ErrorCount, report.WarningCount)
	}
	if !report.BookTitleMatchesGrammar {
		t.Fatal("expected book title to match grammar")
	}
	lr := report.Lessons[0]
	if lr.WordCount != 4 || lr.OrderPassed != 4 || lr.GrammarCount != 1 {
		t.Fatalf("unexpected lesson report: %+v", lr)
	}
	if len(report.Grammar[0].Matches) != 3 {
		t.Fatalf("expected 3 grammar matches, got %d", len(report.Grammar[0].Matches))
	}
}

func TestLoadSaveRoundTripJSONAndCSV(t *testing.T) {
	dir := t.TempDir()
	ws := NewTemplateWorkspace()

	coursePath := filepath.Join(dir, "book.json")
	if err := SaveCourseFile(coursePath, ws.Book); err != nil {
		t.Fatalf("SaveCourseFile: %v", err)
	}
	loaded, err := LoadCourseFile(coursePath)
	if err != nil {
		t.Fatalf("LoadCourseFile json: %v", err)
	}
	if loaded.Book != ws.Book.Book || len(loaded.Lessons) != 1 || len(loaded.Lessons[0].Words) != 4 {
		t.Fatalf("round-tripped course = %+v", loaded)
	}

	grammarPath := filepath.Join(dir, "grammar.json")
	if err := SaveGrammarFile(grammarPath, ws.Grammar); err != nil {
		t.Fatalf("SaveGrammarFile: %v", err)
	}
	loadedGrammar, err := LoadGrammarFile(grammarPath)
	if err != nil {
		t.Fatalf("LoadGrammarFile: %v", err)
	}
	if loadedGrammar.Book != ws.Grammar.Book || len(loadedGrammar.Points) != 1 {
		t.Fatalf("round-tripped grammar = %+v", loadedGrammar)
	}

	csvPath := filepath.Join(dir, "sample.csv")
	csv := "book,lesson,title,type,ja,kana,zh,pos,speaker\n" +
		"Demo,1,Station,word,駅,えき,車站,名詞,\n" +
		"Demo,1,,example,駅で切符を買います。,,在車站買票。,,\n"
	if err := os.WriteFile(csvPath, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	fromCSV, err := LoadCourseFile(csvPath)
	if err != nil {
		t.Fatalf("LoadCourseFile csv: %v", err)
	}
	if fromCSV.Book != "Demo" || len(fromCSV.Lessons[0].Words) != 1 || len(fromCSV.Lessons[0].Examples) != 1 {
		t.Fatalf("csv course = %+v", fromCSV)
	}
}

func TestValidateOrderAndGrammarDiagnostics(t *testing.T) {
	book := course.File{
		Book: "Test Book",
		Lessons: []course.FileLesson{
			{
				Lesson: 1,
				Title:  "Lesson 1",
				Words: []course.FileWord{
					{Target: "駅", Reading: "えき", Meaning: "車站", POS: "名詞"},
					{Target: "切符", Reading: "kanji切符", Meaning: "車票", POS: "名詞"},
				},
				Examples: []course.FileExample{
					{Target: "これは本です。", Meaning: "這是書。"},
					{Target: "それは本です。", Meaning: "這是書。"},
					{Target: "きれいです。", Meaning: "很漂亮。"},
				},
			},
		},
	}
	grammar := course.GrammarBookFile{
		Book: "Wrong Book",
		Points: []course.GrammarPointDef{
			{
				Key:     "g-bad-regex",
				Lesson:  1,
				Blanks:  []string{"([unclosed"},
				Options: []string{"これ", "それ", "あれ", "どれ"},
			},
			{
				Key:     "g-alike",
				Lesson:  1,
				Blanks:  []string{`^(これ|それ)は`},
				Options: []string{"これ", "それ", "あれ"},
				Alike:   [][]string{{"これ", "それ"}},
			},
		},
	}

	report := Validate(book, grammar, nil)
	if report.BookTitleMatchesGrammar {
		t.Error("expected BookTitleMatchesGrammar = false")
	}
	if report.ErrorCount == 0 || report.WarningCount == 0 {
		t.Fatalf("expected errors and warnings, got %+v", report)
	}
	lr := report.Lessons[0]
	if lr.NonPureKanaCount != 1 {
		t.Errorf("NonPureKanaCount = %d, want 1", lr.NonPureKanaCount)
	}
	if lr.OrderPassed != 0 || lr.OrderPreviews[2].OK || !strings.Contains(lr.OrderPreviews[2].Reason, "outside [3,7]") {
		t.Errorf("unexpected order preview: %+v", lr.OrderPreviews)
	}
	if report.Grammar[0].CompileError == "" {
		t.Error("expected compile error for invalid regex")
	}
	matches := report.Grammar[1].Matches
	if len(matches) != 2 || !matches[1].Repeat || matches[0].EnoughDistractors {
		t.Errorf("unexpected grammar matches: %+v", matches)
	}
}

func TestWorkspaceMutators(t *testing.T) {
	ws := NewTemplateWorkspace()
	ws.ToggleVerbForm(0, "te")
	ws.ToggleVerbForm(0, "nai")
	if !slices.Equal(ws.Book.Lessons[0].VerbForms, []string{"masu", "te", "nai"}) {
		t.Fatalf("verb forms = %v", ws.Book.Lessons[0].VerbForms)
	}
	ws.ToggleVerbForm(0, "te")
	if !slices.Equal(ws.Book.Lessons[0].VerbForms, []string{"masu", "nai"}) {
		t.Fatalf("verb forms after remove = %v", ws.Book.Lessons[0].VerbForms)
	}
	if idx, ok := ws.MoveDialogueLine(0, 0, 1); !ok || idx != 1 || ws.Book.Lessons[0].Dialogue[1].Speaker != "佐藤" {
		t.Fatalf("MoveDialogueLine failed: idx=%d ok=%v lines=%+v", idx, ok, ws.Book.Lessons[0].Dialogue)
	}
}

func TestLessonsWithOneNumberKeepTheirOwnReports(t *testing.T) {
	ws := NewTemplateWorkspace()
	ws.AddLesson()
	ws.Book.Lessons[1].Lesson = ws.Book.Lessons[0].Lesson
	report := Validate(ws.Book, ws.Grammar, nil)
	first, second := report.Lessons[0], report.Lessons[1]
	if first.WordCount != 4 || first.OrderPassed != 4 || first.GrammarCount != 1 || len(first.Diagnostics) != 0 {
		t.Errorf("first lesson = %+v", first)
	}
	if second.WordCount != 0 || len(second.Diagnostics) != 1 {
		t.Errorf("second lesson = %+v", second)
	}
}

func TestRenumberLessonTakesItsGrammarAlong(t *testing.T) {
	ws := NewTemplateWorkspace()
	ws.AddLesson()
	ws.AddGrammarPoint(2)
	for _, number := range []int{0, 2, maxLessonNumber + 1} {
		if err := ws.RenumberLesson(0, number, ws.GrammarPointsIn(1)); err == nil {
			t.Errorf("lesson number %d accepted", number)
		}
	}
	if err := ws.RenumberLesson(0, 12, ws.GrammarPointsIn(1)); err != nil {
		t.Fatal(err)
	}
	if ws.Book.Lessons[0].Lesson != 12 || ws.Grammar.Points[0].Lesson != 12 || ws.Grammar.Points[1].Lesson != 2 {
		t.Fatalf("lessons %+v, points %+v", ws.Book.Lessons, ws.Grammar.Points)
	}
	if !ws.DirtyCourse || !ws.DirtyGrammar {
		t.Fatal("renumbering left a file clean")
	}
}

func TestDeleteLessonTakesItsGrammarAlong(t *testing.T) {
	ws := NewTemplateWorkspace()
	ws.AddLesson()
	ws.AddGrammarPoint(2)
	if !ws.DeleteLesson(0) || len(ws.Grammar.Points) != 1 || ws.Grammar.Points[0].Lesson != 2 {
		t.Fatalf("points after deleting lesson 1: %+v", ws.Grammar.Points)
	}
}

func TestKanaReadingAcceptsWhatTheAppReads(t *testing.T) {
	for _, c := range []struct {
		ja, kana string
		want     bool
	}{
		{"駅", "えき", true},
		{"駅", " えき ", true},
		{"いい", "よい／いい", true},
		{"食べます（食べる）", "たべます（たべる）", true},
		{"コーヒー", "コーヒー", true},
		{"切符", "kippu", false},
		{"切符", "切ぷ", false},
		{"良い／いい", "よい／良い", false},
		{"駅", "", false},
	} {
		if got := KanaReading(course.FileWord{Target: c.ja, Reading: c.kana}); got != c.want {
			t.Errorf("KanaReading(%q, %q) = %v, want %v", c.ja, c.kana, got, c.want)
		}
	}
}
