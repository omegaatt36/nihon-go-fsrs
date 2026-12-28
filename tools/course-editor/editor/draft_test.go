package editor

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestDraftRoundTrip(t *testing.T) {
	w := NewTemplateWorkspace()
	w.AddGrammarPoint(1)
	w.AddWord(0)
	w.GrammarPath, w.grammarOnDisk = "/notes/g.json", digest{1, 2, 3}
	store := &DraftStore{Dir: filepath.Join(t.TempDir(), "state", "drafts")}
	if err := store.Keep(w); err != nil {
		t.Fatal(err)
	}
	draft, err := store.Find(w.DraftName())
	if err != nil || draft == nil {
		t.Fatalf("draft %v, %v", draft, err)
	}
	s := newTestSession()
	s.Restore(draft)
	v := s.View()
	if !reflect.DeepEqual(v.Book, w.Book) || !reflect.DeepEqual(v.Grammar, w.Grammar) || v.GrammarPath != w.GrammarPath || v.grammarOnDisk != w.grammarOnDisk {
		t.Fatalf("restored %+v", v.Workspace)
	}
	if runtime.GOOS != "windows" {
		for path, want := range map[string]os.FileMode{store.Dir: 0o700, store.file(w.DraftName()): 0o600} {
			if info, err := os.Stat(path); err != nil || info.Mode().Perm() != want {
				t.Errorf("%s: mode %v, %v, want %v", path, info.Mode().Perm(), err, want)
			}
		}
	}
}

func TestDraftHoldsOnlyWhatIsUnsaved(t *testing.T) {
	w := NewTemplateWorkspace()
	w.AddWord(0)
	store := &DraftStore{Dir: t.TempDir()}
	if err := store.Keep(w); err != nil {
		t.Fatal(err)
	}
	if draft, err := store.Find(w.DraftName()); err != nil || draft.Course == nil || draft.Grammar != nil {
		t.Fatalf("draft %+v, %v", draft, err)
	}
}

func TestDraftDirFollowsXDG(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	if dir, err := DefaultDraftDir(); err != nil || dir != filepath.Join(state, "nihon-go-course-editor", "drafts") {
		t.Fatalf("%q, %v", dir, err)
	}
}
