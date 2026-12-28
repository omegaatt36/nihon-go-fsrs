package main

import (
	"path/filepath"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func openTestFolder(t *testing.T, titles ...string) *studio {
	t.Helper()
	dir := t.TempDir()
	for _, title := range titles {
		b := course.File{Book: title, Lessons: []course.FileLesson{{Lesson: 1, Title: "L1"}}}
		if err := editor.SaveCourseFile(filepath.Join(dir, "courses", title+".json"), b); err != nil {
			t.Fatal(err)
		}
	}
	slots, err := editor.ScanCourseDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	ws, err := loadInitialWorkspace(slots[0].CoursePath, slots[0].GrammarPath)
	if err != nil {
		t.Fatal(err)
	}
	folder := editor.Folder{Dir: dir, Books: slots, Active: slots[0].Key}
	return newStudio(nil, editor.NewSession(ws, nil, folder), flexokiFamily(), false, "", nil, nil)
}

func addTestPoint(t *testing.T, s *studio, path string) {
	t.Helper()
	s.session.AddPoint()
	s.grammarBlanks.Set("(a)")
	s.grammarOptions.Set("a\nb\nc\nd")
	written := s.session.View().Snapshot()
	if err := written.WriteGrammar(path, false); err != nil {
		t.Fatal(err)
	}
	s.session.GrammarSaved(&written)
	s.grammarNote.Set("not saved yet")
}

func TestNewGrammarStaysWithItsBook(t *testing.T) {
	for name, file := range map[string]string{
		"in the grammar folder": filepath.Join("grammar", "rules.json"),
		"outside of it":         "elsewhere.json",
	} {
		t.Run(name, func(t *testing.T) {
			s := openTestFolder(t, "A", "B")
			a, b := s.session.View().Folder.Books[0].Key, s.session.View().Folder.Books[1].Key
			path := filepath.Join(s.session.View().Folder.Dir, file)
			addTestPoint(t, s, path)
			s.saveAllShortcut()
			if s.session.View().DirtyGrammar {
				t.Fatalf("save failed: %s", s.statusText.Get())
			}
			if s.selectedBook.Get() != a {
				t.Errorf("selected %q after the save, want %q", s.selectedBook.Get(), a)
			}
			s.switchFolderBook(b)
			if len(s.session.View().Grammar.Points) != 0 {
				t.Fatalf("book B shows the grammar of A: %+v", s.session.View().Grammar)
			}
			s.switchFolderBook(a)
			if s.session.View().GrammarPath != path || len(s.session.View().Grammar.Points) != 1 {
				t.Fatalf("grammar after switching back = %q with %d points", s.session.View().GrammarPath, len(s.session.View().Grammar.Points))
			}
		})
	}
}

func TestOpenCourseReplacesTheOldGrammar(t *testing.T) {
	s := openTestFolder(t, "A", "B")
	paths := []string{s.session.View().Folder.Books[0].Key, s.session.View().Folder.Books[1].Key}
	addTestPoint(t, s, filepath.Join(s.session.View().Folder.Dir, "grammar", "a.json"))
	s.saveAllShortcut()

	s.openCourse(paths[1])
	if s.session.View().Book.Book != "B" || s.session.View().Grammar.Book != "B" || s.session.View().GrammarPath != "" || len(s.session.View().Grammar.Points) != 0 {
		t.Fatalf("opened %q with grammar %+v from %q", s.session.View().Book.Book, s.session.View().Grammar, s.session.View().GrammarPath)
	}
	if s.selectedBook.Get() != paths[1] {
		t.Errorf("selected %q, want %q", s.selectedBook.Get(), paths[1])
	}
	s.openCourse(paths[0])
	if len(s.session.View().Grammar.Points) != 1 {
		t.Fatalf("paired grammar not opened: %+v", s.session.View().Grammar)
	}
}

func TestOpenCourseFromSampleDropsSampleGrammar(t *testing.T) {
	folder := openTestFolder(t, "A")
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.openCourse(folder.session.View().Folder.Books[0].Key)
	s.lessonTitle.Set("edited")
	s.saveAllShortcut()
	if s.session.View().DirtyCourse || len(s.session.View().Grammar.Points) != 0 {
		t.Fatalf("status %q, grammar %+v", s.statusText.Get(), s.session.View().Grammar)
	}
}

func TestOpenCourseAsksOnlyForWhatItDrops(t *testing.T) {
	s := openTestFolder(t, "A", "B")
	addTestPoint(t, s, filepath.Join(s.session.View().Folder.Dir, "grammar", "a.json"))
	a, b := s.session.View().Folder.Books[0].Key, s.session.View().Folder.Books[1].Key

	s.ask = func(q question) string {
		t.Errorf("asked %q when nothing is lost", q.message)
		return ""
	}
	s.openCourse(a)
	if !s.session.View().DirtyGrammar || len(s.session.View().Grammar.Points) != 1 {
		t.Fatal("reopening the course dropped its unsaved grammar")
	}

	var asked string
	s.ask = func(q question) string {
		asked = q.message
		return ""
	}
	s.openCourse(b)
	if asked != "Discard unsaved grammar changes?" || s.session.View().Book.Book != "A" {
		t.Fatalf("asked %q, now on %q", asked, s.session.View().Book.Book)
	}
}
