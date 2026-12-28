package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func TestBusyStudioKeepsCurrentWorkspace(t *testing.T) {
	dir := t.TempDir()
	w := editor.NewTemplateWorkspace()
	w.CoursePath = filepath.Join(dir, "current.json")
	w.GrammarPath = filepath.Join(dir, "grammar.json")
	next := filepath.Join(dir, "next.json")
	if err := editor.SaveCourseFile(next, w.Book); err != nil {
		t.Fatal(err)
	}
	slots := []editor.BookSlot{{Key: w.CoursePath, CoursePath: w.CoursePath}, {Key: next, CoursePath: next}}
	s := newStudio(nil, editor.NewSession(w, nil, editor.Folder{Dir: dir, Books: slots, Active: w.CoursePath}), flexokiFamily(), false, "", nil, nil)
	s.fileMu.Lock()
	s.switchFolderBook(next)
	s.lessonTitle.Set("edited")
	s.saveAllShortcut()
	s.fileMu.Unlock()
	if v := s.session.View(); v.CoursePath != w.CoursePath || s.selectedBook.Get() != w.CoursePath || !v.DirtyCourse {
		t.Fatal("overlapping action replaced the workspace or cleared pending changes")
	}
	if _, err := os.Stat(w.CoursePath); !os.IsNotExist(err) {
		t.Fatalf("unexpected write: %v", err)
	}
	s.saveAllShortcut()
	if s.session.View().DirtyCourse {
		t.Fatalf("save failed: %s", s.statusText.Get())
	}
	if _, err := editor.LoadCourseFile(w.CoursePath); err != nil {
		t.Fatal(err)
	}
}

func TestFolderCheckExitCode(t *testing.T) {
	dir := t.TempDir()
	if err := editor.SaveCourseFile(filepath.Join(dir, "book.json"), editor.NewTemplateWorkspace().Book); err != nil {
		t.Fatal(err)
	}
	if runFolderCheck(dir, nil) != 0 {
		t.Fatal("valid folder failed")
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runFolderCheck(dir, nil) == 0 {
		t.Fatal("broken folder passed")
	}
}

func TestSaveAsksBeforeReplacingOutsideChanges(t *testing.T) {
	s := openTestFolder(t, "A")
	path := s.session.View().Folder.Books[0].Key
	s.lessonTitle.Set("mine")
	outside, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	outside = append(outside, '\n')
	if err := os.WriteFile(path, outside, 0o600); err != nil {
		t.Fatal(err)
	}

	asked, reply := 0, ""
	s.ask = func(question) string { asked++; return reply }
	s.saveAllShortcut()
	if got, _ := os.ReadFile(path); asked != 1 || string(got) != string(outside) || !s.session.View().DirtyCourse {
		t.Fatalf("asked %d times, dirty=%v, file = %s", asked, s.session.View().DirtyCourse, got)
	}
	reply = replace
	s.saveAllShortcut()
	if in, err := editor.LoadCourseFile(path); err != nil || in.Lessons[0].Title != "mine" || s.session.View().DirtyCourse {
		t.Fatalf("replaced file = %+v, %v (%s)", in, err, s.statusText.Get())
	}
	s.lessonTitle.Set("mine again")
	s.saveAllShortcut()
	if asked != 2 || s.session.View().DirtyCourse {
		t.Fatalf("asked %d times in total, want 2 (%s)", asked, s.statusText.Get())
	}
}
