package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func reopen(t *testing.T, s *studio, bookIdx int) *studio {
	t.Helper()
	folder := s.session.View().Folder
	slot := folder.Books[bookIdx]
	ws, err := loadInitialWorkspace(slot.CoursePath, slot.GrammarPath)
	if err != nil {
		t.Fatal(err)
	}
	folder.Active = slot.Key
	next := newStudio(nil, editor.NewSession(ws, nil, folder), flexokiFamily(), false, "", nil, s.drafts.store)
	next.opened("opened", true)
	return next
}

func openTestFolderWithDrafts(t *testing.T, titles ...string) *studio {
	t.Helper()
	s := openTestFolder(t, titles...)
	s.drafts = newDrafts(s.session, &editor.DraftStore{Dir: filepath.Join(t.TempDir(), "drafts")}, s.draftFailed)
	return s
}

func draftFiles(t *testing.T, s *studio) int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(s.drafts.store.Dir, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	return len(files)
}

func TestUnsavedWorkIsBackAfterACrash(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := openTestFolderWithDrafts(t, "A")
		s.lessonTitle.Set("half")
		s.lessonTitle.Set("half done")
		s.session.AddPoint()
		if draftFiles(t, s) != 0 {
			t.Fatal("wrote a draft on every key")
		}
		time.Sleep(draftDelay)
		synctest.Wait()

		next := reopen(t, s, 0)
		v := next.session.View()
		if v.Lesson().Title != "half done" || len(v.Grammar.Points) != 1 || !v.DirtyCourse || !v.DirtyGrammar {
			t.Fatalf("came back with %+v, dirty %v/%v (%s)", v.Lesson(), v.DirtyCourse, v.DirtyGrammar, next.statusText.Get())
		}
		if !strings.HasPrefix(next.statusText.Get(), "Restored unsaved changes from ") {
			t.Errorf("status %q", next.statusText.Get())
		}
		next.undo()
		if v := next.session.View(); v.Lesson().Title != "L1" || v.Dirty() {
			t.Fatalf("undo gives %+v, dirty %v", v.Lesson(), v.Dirty())
		}
		time.Sleep(draftDelay)
		synctest.Wait()
		if draftFiles(t, s) != 0 {
			t.Error("a draft is left for a book without changes")
		}
	})
}

func TestLeavingABookKeepsOrDropsItsDraft(t *testing.T) {
	for reply, want := range map[string]string{keepDraft: "mine", discard: "L1"} {
		t.Run(reply, func(t *testing.T) {
			s := openTestFolderWithDrafts(t, "A", "B")
			books := s.session.View().Folder.Books
			s.lessonTitle.Set("mine")
			if err := s.drafts.keepNow(); err != nil {
				t.Fatal(err)
			}
			s.ask = func(q question) string {
				if !slices.Equal(q.choices, []string{keepDraft, discard}) {
					t.Errorf("offered %q", q.choices)
				}
				return reply
			}
			s.switchFolderBook(books[1].Key)
			if v := s.session.View(); v.Book.Book != "B" || v.Dirty() {
				t.Fatalf("now on %q, dirty %v", v.Book.Book, v.Dirty())
			}
			s.switchFolderBook(books[0].Key)
			if got := s.lessonTitle.Get(); got != want {
				t.Fatalf("back on A with %q, want %q (%s)", got, want, s.statusText.Get())
			}
		})
	}
}

func TestSavingClearsTheDraft(t *testing.T) {
	s := openTestFolderWithDrafts(t, "A")
	s.lessonTitle.Set("mine")
	if err := s.drafts.keepNow(); err != nil || draftFiles(t, s) != 1 {
		t.Fatalf("%d drafts, %v", draftFiles(t, s), err)
	}
	s.saveAllShortcut()
	if draftFiles(t, s) != 0 {
		t.Fatalf("the draft outlived the save (%s)", s.statusText.Get())
	}
}

func TestRestoredDraftStillNoticesOutsideChanges(t *testing.T) {
	s := openTestFolderWithDrafts(t, "A")
	path := s.session.View().CoursePath
	s.lessonTitle.Set("mine")
	if err := s.drafts.keepNow(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	next := reopen(t, s, 0)
	asked := ""
	next.ask = func(q question) string { asked = q.title; return "" }
	next.saveAllShortcut()
	if asked != "File Changed on Disk" || !next.session.View().DirtyCourse {
		t.Fatalf("asked %q, status %q", asked, next.statusText.Get())
	}
}

func TestUnreadableDraftIsLeftAlone(t *testing.T) {
	s := openTestFolderWithDrafts(t, "A")
	s.lessonTitle.Set("mine")
	if err := s.drafts.keepNow(); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(s.drafts.store.Dir, "*.json"))
	if err := os.WriteFile(files[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	next := reopen(t, s, 0)
	if err := next.drafts.keepNow(); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(next.statusText.Get(), "Draft failed: ") || draftFiles(t, s) != 1 {
		t.Fatalf("status %q with %d drafts", next.statusText.Get(), draftFiles(t, s))
	}
}

func TestFailedDraftKeepsTheBookOpen(t *testing.T) {
	s := openTestFolderWithDrafts(t, "A", "B")
	blocked := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s.drafts.store.Dir = blocked
	s.lessonTitle.Set("mine")
	s.ask = func(question) string { return keepDraft }
	s.switchFolderBook(s.session.View().Folder.Books[1].Key)
	if v := s.session.View(); v.Lesson().Title != "mine" || !strings.HasPrefix(s.statusText.Get(), "Draft failed: ") {
		t.Fatalf("on %q with status %q", v.Book.Book, s.statusText.Get())
	}
}
