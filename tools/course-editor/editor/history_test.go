package editor

import (
	"path/filepath"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func undoSteps(s *Session) int {
	n := 0
	for s.View().CanUndo {
		s.Undo()
		n++
	}
	return n
}

func TestTypingInOneFieldIsOneStep(t *testing.T) {
	s := newTestSession()
	for _, text := range []string{"火", "火車", "火車站"} {
		s.EditWord(s.View().Selection.Word, "zh", setZH(text))
	}
	s.EditWord(s.View().Selection.Word, "pos", func(w *course.FileWord) { w.POS = "動詞I" })
	s.SelectWord(1)
	s.EditWord(s.View().Selection.Word, "zh", setZH("票"))
	if got := undoSteps(s); got != 3 {
		t.Fatalf("%d steps, want one per field and word", got)
	}
	if v := s.View(); v.Dirty() || v.Selection.Word != 0 || v.Word().Meaning != "車站" {
		t.Fatalf("back at %+v, dirty=%v", v.Word(), v.Dirty())
	}
}

func TestTypingBackToTheStartLeavesNoStep(t *testing.T) {
	s := newTestSession()
	s.EditWord(s.View().Selection.Word, "zh", setZH("車"))
	s.EditWord(s.View().Selection.Word, "zh", setZH("車站"))
	if v := s.View(); v.CanUndo || v.Dirty() {
		t.Fatalf("can undo %v, dirty %v after typing the same text again", v.CanUndo, v.Dirty())
	}
}

func TestEveryActionCanBeUndone(t *testing.T) {
	for name, act := range map[string]func(*Session){
		"add lesson":     (*Session).AddLesson,
		"delete lesson":  func(s *Session) { s.DeleteLesson() },
		"renumber":       func(s *Session) { _ = s.RenumberLesson(7) },
		"add word":       (*Session).AddWord,
		"delete word":    (*Session).DeleteWord,
		"add example":    (*Session).AddExample,
		"delete example": (*Session).DeleteExample,
		"add line":       (*Session).AddLine,
		"delete line":    (*Session).DeleteLine,
		"move line":      func(s *Session) { s.MoveLine(1) },
		"add point":      (*Session).AddPoint,
		"delete point":   (*Session).DeletePoint,
		"verb form":      func(s *Session) { s.ToggleVerbForm("te") },
		"adjective form": func(s *Session) { s.ToggleAdjForm("te") },
		"book title":     func(s *Session) { s.EditBook("title", func(b *course.File) { b.Book = "x" }) },
		"grammar title":  func(s *Session) { s.EditGrammarBook("x") },
	} {
		t.Run(name, func(t *testing.T) {
			s := newTestSession()
			start := s.View()
			act(s)
			changed := s.View()
			if !changed.Dirty() || !changed.CanUndo {
				t.Fatalf("dirty=%v, can undo=%v", changed.Dirty(), changed.CanUndo)
			}
			s.Undo()
			if v := s.View(); v.Dirty() || v.Selection != start.Selection || v.CanUndo || !v.CanRedo {
				t.Fatalf("undo left dirty=%v at %+v", v.Dirty(), v.Selection)
			}
			s.Redo()
			if v := s.View(); v.DirtyCourse != changed.DirtyCourse || v.DirtyGrammar != changed.DirtyGrammar || v.Selection != changed.Selection {
				t.Fatalf("redo gave dirty=%v/%v at %+v, want %+v", v.DirtyCourse, v.DirtyGrammar, v.Selection, changed.Selection)
			}
		})
	}
}

func TestUndoPastASaveIsUnsaved(t *testing.T) {
	s := newTestSession()
	s.EditWord(s.View().Selection.Word, "zh", setZH("saved"))
	saved := s.View().Snapshot()
	if err := saved.WriteCourse(filepath.Join(t.TempDir(), "a.json"), false); err != nil {
		t.Fatal(err)
	}
	s.CourseSaved(&saved)
	s.EditWord(s.View().Selection.Word, "zh", setZH("later"))
	s.Undo()
	if v := s.View(); v.DirtyCourse || v.Word().Meaning != "saved" {
		t.Fatalf("at the saved text %q dirty=%v", v.Word().Meaning, v.DirtyCourse)
	}
	s.Undo()
	if v := s.View(); !v.DirtyCourse || v.Word().Meaning != "車站" {
		t.Fatalf("before the save %q dirty=%v", v.Word().Meaning, v.DirtyCourse)
	}
	s.Redo()
	if s.View().DirtyCourse {
		t.Fatal("back at the saved text, still unsaved")
	}
}

func TestOpeningForgetsTheHistory(t *testing.T) {
	s := newTestSession()
	s.AddWord()
	s.Undo()
	s.AddWord()
	s.Open(NewTemplateWorkspace(), "")
	if v := s.View(); v.CanUndo || v.CanRedo {
		t.Fatal("the last book can still be undone in this one")
	}
}

func TestUndoKeepsTheLastSteps(t *testing.T) {
	s := newTestSession()
	for range undoLimit + 5 {
		s.AddWord()
	}
	if got := undoSteps(s); got != undoLimit || len(s.View().Lesson().Words) != 4+5 {
		t.Fatalf("%d steps back to %d words", got, len(s.View().Lesson().Words))
	}
}
