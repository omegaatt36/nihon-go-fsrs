package editor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

type Draft struct {
	KeptAt  time.Time     `json:"kept_at"`
	Of      string        `json:"of"`
	Course  *DraftCourse  `json:"course,omitempty"`
	Grammar *DraftGrammar `json:"grammar,omitempty"`
}

type DraftCourse struct {
	Book   course.File `json:"book"`
	OnDisk string      `json:"on_disk"`
}

type DraftGrammar struct {
	Path   string                 `json:"path"`
	Book   course.GrammarBookFile `json:"book"`
	OnDisk string                 `json:"on_disk"`
}

type DraftStore struct{ Dir string }

func DefaultDraftDir() (string, error) {
	if state := os.Getenv("XDG_STATE_HOME"); filepath.IsAbs(state) {
		return filepath.Join(state, "nihon-go-course-editor", "drafts"), nil
	}
	if runtime.GOOS == "linux" {
		home, err := os.UserHomeDir()
		return filepath.Join(home, ".local", "state", "nihon-go-course-editor", "drafts"), err
	}
	config, err := os.UserConfigDir()
	return filepath.Join(config, "nihon-go-course-editor", "drafts"), err
}

func (w *Workspace) DraftName() string {
	path := w.CoursePath
	if path == "" {
		path = w.GrammarPath
	}
	if path == "" {
		return "untitled"
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path
}

func (d *DraftStore) file(name string) string {
	sum := sha256.Sum256([]byte(name))
	return filepath.Join(d.Dir, hex.EncodeToString(sum[:16])+".json")
}

func (d *DraftStore) Keep(w *Workspace) error {
	draft := Draft{KeptAt: time.Now(), Of: w.DraftName()}
	if w.DirtyCourse {
		draft.Course = &DraftCourse{Book: w.Book, OnDisk: w.courseOnDisk.text()}
	}
	if w.DirtyGrammar {
		draft.Grammar = &DraftGrammar{Path: w.GrammarPath, Book: w.Grammar, OnDisk: w.grammarOnDisk.text()}
	}
	data, err := MarshalJSONPretty(draft)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(d.Dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(d.file(draft.Of), data)
}

func (d *DraftStore) Find(name string) (*Draft, error) {
	data, err := os.ReadFile(d.file(name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var draft Draft
	if err := json.Unmarshal(data, &draft); err != nil {
		return nil, fmt.Errorf("read %s: %w", d.file(name), err)
	}
	return &draft, nil
}

func (d *DraftStore) Drop(name string) error {
	if err := os.Remove(d.file(name)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Session) Restore(d *Draft) (restored bool) {
	s.edit(editKey{area: AreaBook}, func() bool {
		if d.Course != nil {
			s.ws.Book, s.ws.DirtyCourse, s.ws.courseOnDisk = d.Course.Book, true, digestOf(d.Course.OnDisk)
		}
		if d.Grammar != nil {
			s.ws.Grammar, s.ws.DirtyGrammar = d.Grammar.Book, true
			s.ws.GrammarPath, s.ws.grammarOnDisk = d.Grammar.Path, digestOf(d.Grammar.OnDisk)
		}
		s.selectLesson(0)
		restored = d.Course != nil || d.Grammar != nil
		return restored
	})
	return restored
}

func (d digest) text() string {
	if d == (digest{}) {
		return ""
	}
	return hex.EncodeToString(d[:])
}

func digestOf(text string) digest {
	sum, err := hex.DecodeString(text)
	if err != nil || len(sum) != len(digest{}) {
		return digest{}
	}
	return digest(sum)
}
