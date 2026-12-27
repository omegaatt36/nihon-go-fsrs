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
	family := flexokiFamily()
	s := newStudio(nil, w, family, false, "", nil, nil, dir, slots)
	s.fileMu.Lock()
	s.switchFolderBook(next)
	w.DirtyCourse = true
	s.saveAllShortcut()
	s.fileMu.Unlock()
	if s.ws != w || !w.DirtyCourse {
		t.Fatal("overlapping action replaced the workspace or cleared pending changes")
	}
	if _, err := os.Stat(w.CoursePath); !os.IsNotExist(err) {
		t.Fatalf("unexpected write: %v", err)
	}
	s.saveAllShortcut()
	if w.DirtyCourse {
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
