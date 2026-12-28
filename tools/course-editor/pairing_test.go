package main

import (
	"path/filepath"
	"slices"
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
	return newStudio(nil, ws, flexokiFamily(), false, "", nil, nil, dir, slots)
}

func addTestPoint(s *studio, path string) {
	s.addGrammarPoint()
	s.grammarBlanks.Set("(a)")
	s.grammarOptions.Set("a\nb\nc\nd")
	s.ws.GrammarPath = path
}

func TestNewGrammarStaysWithItsBook(t *testing.T) {
	for name, file := range map[string]string{
		"in the grammar folder": filepath.Join("grammar", "rules.json"),
		"outside of it":         "elsewhere.json",
	} {
		t.Run(name, func(t *testing.T) {
			s := openTestFolder(t, "A", "B")
			a, b := s.folderBooks[0].Key, s.folderBooks[1].Key
			path := filepath.Join(s.folderDir, file)
			addTestPoint(s, path)
			s.saveAllShortcut()
			if s.ws.DirtyGrammar {
				t.Fatalf("save failed: %s", s.statusText.Get())
			}
			if s.selectedBook.Get() != a {
				t.Errorf("selected %q after the save, want %q", s.selectedBook.Get(), a)
			}
			s.switchFolderBook(b)
			if len(s.ws.Grammar.Points) != 0 {
				t.Fatalf("book B shows the grammar of A: %+v", s.ws.Grammar)
			}
			s.switchFolderBook(a)
			if s.ws.GrammarPath != path || len(s.ws.Grammar.Points) != 1 {
				t.Fatalf("grammar after switching back = %q with %d points", s.ws.GrammarPath, len(s.ws.Grammar.Points))
			}
		})
	}
}

func TestOpenCourseReplacesTheOldGrammar(t *testing.T) {
	s := openTestFolder(t, "A", "B")
	paths := []string{s.folderBooks[0].Key, s.folderBooks[1].Key}
	addTestPoint(s, filepath.Join(s.folderDir, "grammar", "a.json"))
	s.saveAllShortcut()

	s.openCourse(paths[1])
	if s.ws.Book.Book != "B" || s.ws.Grammar.Book != "B" || s.ws.GrammarPath != "" || len(s.ws.Grammar.Points) != 0 {
		t.Fatalf("opened %q with grammar %+v from %q", s.ws.Book.Book, s.ws.Grammar, s.ws.GrammarPath)
	}
	if s.selectedBook.Get() != paths[1] {
		t.Errorf("selected %q, want %q", s.selectedBook.Get(), paths[1])
	}
	s.openCourse(paths[0])
	if len(s.ws.Grammar.Points) != 1 {
		t.Fatalf("paired grammar not opened: %+v", s.ws.Grammar)
	}
}

func TestOpenCourseFromSampleDropsSampleGrammar(t *testing.T) {
	folder := openTestFolder(t, "A")
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.openCourse(folder.folderBooks[0].Key)
	s.lessonTitle.Set("edited")
	s.saveAllShortcut()
	if s.ws.DirtyCourse || len(s.ws.Grammar.Points) != 0 {
		t.Fatalf("status %q, grammar %+v", s.statusText.Get(), s.ws.Grammar)
	}
}

func TestOpenCourseAsksOnlyForWhatItDrops(t *testing.T) {
	s := openTestFolder(t, "A", "B")
	addTestPoint(s, filepath.Join(s.folderDir, "grammar", "a.json"))
	a, b := s.folderBooks[0].Key, s.folderBooks[1].Key

	s.discardPrompt = func(parts []string) bool {
		t.Errorf("asked to discard %v when nothing is lost", parts)
		return false
	}
	s.openCourse(a)
	if !s.ws.DirtyGrammar || len(s.ws.Grammar.Points) != 1 {
		t.Fatal("reopening the course dropped its unsaved grammar")
	}

	var asked []string
	s.discardPrompt = func(parts []string) bool {
		asked = parts
		return false
	}
	s.openCourse(b)
	if !slices.Equal(asked, []string{"grammar"}) || s.ws.Book.Book != "A" {
		t.Fatalf("asked %v, now on %q", asked, s.ws.Book.Book)
	}
}
