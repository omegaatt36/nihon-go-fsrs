package editor

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestImportRequiresSeparateJSON(t *testing.T) {
	for name, source := range map[string]string{
		"words.csv":    "book,lesson,title,type,ja,kana,zh,pos\nDemo,1,L1,word,山,やま,山,名詞\n",
		"words.tsv":    "book\tlesson\ttitle\ttype\tja\tkana\tzh\tpos\nDemo\t1\tL1\tword\t山\tやま\t山\t名詞\n",
		"lesson.json":  `{"book":"Demo","lesson":1,"title":"L1"}`,
		"lessons.json": `[{"book":"Demo","lesson":1,"title":"L1"}]`,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
				t.Fatal(err)
			}
			var w Workspace
			if err := w.OpenCourse(path); err != nil {
				t.Fatal(err)
			}
			if !w.ImportOnly || w.WriteCourse(path, false) == nil {
				t.Fatal("import could overwrite its source")
			}
			dest := filepath.Join(dir, "out.json")
			if err := w.WriteCourse(dest, false); err != nil {
				t.Fatal(err)
			}
			if w.WriteGrammar(path, false) == nil || w.WriteGrammar(dest, false) == nil {
				t.Fatal("grammar could overwrite course")
			}
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != source {
				t.Fatalf("source changed: %v", err)
			}
			out, err := LoadCourseFile(dest)
			if err != nil || out.Partial || out.Book != "Demo" {
				t.Fatalf("converted book: %+v, %v", out, err)
			}
			w.CourseSaved(&w)
			if w.ImportOnly || w.CoursePath != dest || w.DirtyCourse {
				t.Fatal("saved book still treated as import")
			}
		})
	}
}

func TestSnapshotKeepsEditsDirty(t *testing.T) {
	w := NewTemplateWorkspace()
	w.Grammar.Points[0].Alike = [][]string{{"a", "b"}}
	saved := w.Snapshot()
	w.Book.Lessons[0].Words[0].Target = "山"
	w.Grammar.Points[0].Alike[0][0] = "c"
	w.CourseSaved(&saved)
	w.GrammarSaved(&saved)
	if !w.DirtyCourse || !w.DirtyGrammar {
		t.Fatal("save cleared edits made after snapshot")
	}
	if saved.Book.Lessons[0].Words[0].Target == "山" || saved.Grammar.Points[0].Alike[0][0] != "a" {
		t.Fatal("snapshot mutated")
	}
	current := w.Snapshot()
	w.CourseSaved(&current)
	w.GrammarSaved(&current)
	if w.DirtyCourse || w.DirtyGrammar {
		t.Fatal("unchanged snapshot still dirty")
	}
}

func TestAtomicSavePermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	path := filepath.Join(t.TempDir(), "book.json")
	for i, mode := range []os.FileMode{0o600, 0o640, 0o600} {
		if i > 0 {
			if err := os.Chmod(path, mode); err != nil {
				t.Fatal(err)
			}
		}
		if err := SaveCourseFile(path, NewTemplateWorkspace().Book); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != mode {
			t.Fatalf("got %o, want %o", info.Mode().Perm(), mode)
		}
	}
}

func TestLessonRetainsDiagnostics(t *testing.T) {
	w := NewTemplateWorkspace()
	w.Book.Lessons[0].Words[0].Reading = ""
	r := Validate(w.Book, w.Grammar, nil)
	ds := r.Lessons[0].Diagnostics
	if r.WarningCount == 0 || len(ds) == 0 || !strings.Contains(ds[0].Message, "kana is empty") {
		t.Fatalf("missing lesson warning: %+v", ds)
	}
}

func TestFolderReportsBrokenAndConflictingGrammar(t *testing.T) {
	dir := t.TempDir()
	w := NewTemplateWorkspace()
	if err := w.WriteCourse(filepath.Join(dir, "book.json"), false); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first", "second"} {
		w.Grammar.Book = name
		if err := SaveGrammarFile(filepath.Join(dir, "grammar", name+".json"), w.Grammar); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "grammar", "bad.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	slots, err := ScanCourseDir(dir)
	if len(slots) != 1 || err == nil || !strings.Contains(err.Error(), "bad.json") || !strings.Contains(err.Error(), "duplicate grammar point key") {
		t.Fatalf("slots=%v errors=%v", slots, err)
	}
}

func TestGeneratedKeysIncludeBookAndSurviveDeletion(t *testing.T) {
	var a, b Workspace
	a.Book.Book = "First"
	b.Book.Book = "Second"
	a.AddGrammarPoint(1)
	b.AddGrammarPoint(1)
	if a.Grammar.Points[0].Key == b.Grammar.Points[0].Key {
		t.Fatal("same key across books")
	}
	a.AddGrammarPoint(1)
	a.DeleteGrammarPoint(0)
	a.AddGrammarPoint(1)
	if a.Grammar.Points[0].Key == a.Grammar.Points[1].Key {
		t.Fatal("key reused after deletion")
	}
}

func TestPackGrammarRejectsBOM(t *testing.T) {
	path := filepath.Join(t.TempDir(), "grammar.json")
	if err := os.WriteFile(path, []byte("\ufeff"+`{"book":"Demo","points":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadGrammarFile(path); err == nil {
		t.Fatal("accepted a file the data pack loader rejects")
	}
}

func TestSaveRejectsGrammarTheServerCannotLoad(t *testing.T) {
	for name, breakIt := range map[string]func(*Workspace){
		"new point without blanks": func(w *Workspace) { w.AddGrammarPoint(1) },
		"duplicate key":            func(w *Workspace) { w.Grammar.Points = append(w.Grammar.Points, w.Grammar.Points[0]) },
		"invalid regexp":           func(w *Workspace) { w.Grammar.Points[0].Blanks = []string{"(["} },
		"empty book title":         func(w *Workspace) { w.Grammar.Book = " " },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "grammar.json")
			w := NewTemplateWorkspace()
			if err := w.WriteGrammar(path, false); err != nil {
				t.Fatal(err)
			}
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			breakIt(w)
			if err := w.WriteGrammar(path, false); err == nil {
				t.Fatal("saved a grammar file that stops the server from starting")
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != string(before) {
				t.Fatalf("a refused save changed the file: %v", err)
			}
		})
	}
}

func TestSaveNoticesOutsideChanges(t *testing.T) {
	dir := t.TempDir()
	coursePath, grammarPath := filepath.Join(dir, "book.json"), filepath.Join(dir, "grammar.json")
	seed := NewTemplateWorkspace()
	if err := seed.WriteCourse(coursePath, false); err != nil {
		t.Fatal(err)
	}
	if err := seed.WriteGrammar(grammarPath, false); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path  string
		write func(*Workspace, bool) error
	}{
		"course":  {coursePath, func(w *Workspace, overwrite bool) error { return w.WriteCourse(coursePath, overwrite) }},
		"grammar": {grammarPath, func(w *Workspace, overwrite bool) error { return w.WriteGrammar(grammarPath, overwrite) }},
	} {
		t.Run(name, func(t *testing.T) {
			var w Workspace
			if err := w.OpenCourse(coursePath); err != nil {
				t.Fatal(err)
			}
			if err := w.OpenGrammar(grammarPath); err != nil {
				t.Fatal(err)
			}
			if err := c.write(&w, false); err != nil {
				t.Fatalf("save of an untouched file: %v", err)
			}
			raw, err := os.ReadFile(c.path)
			if err != nil {
				t.Fatal(err)
			}
			outside := append(raw, '\n')
			if err := os.WriteFile(c.path, outside, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := c.write(&w, false); !errors.Is(err, ErrChangedOnDisk) {
				t.Fatalf("save over an outside change = %v, want ErrChangedOnDisk", err)
			}
			if got, _ := os.ReadFile(c.path); string(got) != string(outside) {
				t.Fatal("a refused save replaced the outside change")
			}
			if err := c.write(&w, true); err != nil {
				t.Fatal(err)
			}
			if err := c.write(&w, false); err != nil {
				t.Fatalf("save after replacing: %v", err)
			}
			if err := os.Remove(c.path); err != nil {
				t.Fatal(err)
			}
			if err := c.write(&w, false); err != nil {
				t.Fatalf("save after the file was deleted: %v", err)
			}
		})
	}
}

func TestSaveWritesThroughSymlink(t *testing.T) {
	dir := t.TempDir()
	target, link := filepath.Join(dir, "real", "book.json"), filepath.Join(dir, "book.json")
	w := NewTemplateWorkspace()
	if err := w.WriteCourse(target, false); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	if err := w.OpenCourse(link); err != nil {
		t.Fatal(err)
	}
	w.Book.Lessons[0].Title = "edited"
	if err := w.WriteCourse(link, false); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the save replaced the link: %v, %v", info, err)
	}
	if in, err := LoadCourseFile(target); err != nil || in.Lessons[0].Title != "edited" {
		t.Fatalf("link target = %+v, %v", in, err)
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := w.WriteCourse(link, false); err == nil {
		t.Fatal("saved through a broken link")
	}
}

func TestSavedEmptyLessonFollowsTheSchema(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book.json")
	w := NewTemplateWorkspace()
	w.AddLesson()
	if err := w.WriteCourse(path, false); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(raw), "null") {
		t.Fatalf("saved %s, %v", raw, err)
	}
}
