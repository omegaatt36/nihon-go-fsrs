package main

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func TestTypingLessonNumberPastAnotherLesson(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.AddLesson()
	ws.AddGrammarPoint(2)
	s := newTestStudio(ws)
	s.lessonSelect.Set(s.lessonRows.Get()[1])

	s.lessonNumber.Set("1")
	if ws.Book.Lessons[1].Lesson != 2 || !strings.Contains(s.lessonError.Get(), "already exists") {
		t.Fatalf("lesson %d, error %q", ws.Book.Lessons[1].Lesson, s.lessonError.Get())
	}
	s.lessonNumber.Set("")
	if s.lessonError.Get() == "" {
		t.Error("an empty number shows no error")
	}
	s.lessonNumber.Set("12")
	if ws.Book.Lessons[1].Lesson != 12 || ws.Grammar.Points[0].Lesson != 1 || ws.Grammar.Points[1].Lesson != 12 || s.lessonError.Get() != "" {
		t.Fatalf("lessons %+v, points %+v, error %q", ws.Book.Lessons, ws.Grammar.Points, s.lessonError.Get())
	}
}

func TestDeletedLessonComesBack(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.deleteLesson()
	if s.hasLesson.Get() || !strings.Contains(s.statusText.Get(), "Undo brings it back") {
		t.Fatalf("lessons %+v, status %q", s.lessonRows.Get(), s.statusText.Get())
	}
	s.undo()
	if v := s.session.View(); len(v.Lesson().Words) != 4 || len(v.Grammar.Points) != 1 || v.Dirty() || s.canUndo.Get() {
		t.Fatalf("after undo: %+v, dirty=%v", v.Lesson(), v.Dirty())
	}
}

func TestUndoShowsWhatItChanged(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.wordSelect.Set(s.wordRows.Get()[2])
	s.wordZH.Set("列車")
	s.wordSelect.Set(s.wordRows.Get()[0])
	s.activeTab.Set(string(editor.AreaGrammar))
	s.undo()
	if s.activeTab.Get() != string(editor.AreaWords) || s.wordZH.Get() != "電車" {
		t.Fatalf("undo shows %q on tab %q", s.wordZH.Get(), s.activeTab.Get())
	}
	s.redo()
	if s.wordZH.Get() != "列車" {
		t.Fatalf("redo shows %q", s.wordZH.Get())
	}
	s.redo()
	if s.statusText.Get() != "Nothing to redo." {
		t.Errorf("status %q", s.statusText.Get())
	}
}

func TestPointOfMissingLessonCanMoveIn(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.AddLesson()
	ws.Grammar.Points[0].Lesson = 7
	s := newTestStudio(ws)
	for _, lesson := range s.lessonRows.Get() {
		s.lessonSelect.Set(lesson)
		if rows := s.grammarRows.Get(); len(rows) != 1 || !strings.Contains(rows[0].Meta, "lesson 7 does not exist") {
			t.Fatalf("%s lists %+v", lesson.Title, rows)
		}
	}
	s.grammarSelect.Set(s.grammarRows.Get()[0])
	if !s.pointCanMove.Get() {
		t.Fatal("the point cannot be moved")
	}
	s.session.MovePointHere()
	if ws.Grammar.Points[0].Lesson != 2 || s.pointCanMove.Get() {
		t.Fatalf("point is in lesson %d", ws.Grammar.Points[0].Lesson)
	}
}

func TestFieldsNeedSomethingToEdit(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	flags := map[string]func() bool{
		"lesson": s.hasLesson.Get, "word": s.hasWord.Get, "example": s.hasExample.Get, "dialogue": s.hasDialogue.Get, "point": s.hasPoint.Get,
	}
	check := func(state string, want map[string]bool) {
		t.Helper()
		for name, get := range flags {
			if get() != want[name] {
				t.Errorf("%s: %s fields enabled = %v, want %v", state, name, get(), want[name])
			}
		}
	}
	check("sample lesson", map[string]bool{"lesson": true, "word": true, "example": true, "dialogue": true, "point": true})
	s.session.AddLesson()
	check("empty lesson", map[string]bool{"lesson": true})
	s.session.AddWord()
	check("one word", map[string]bool{"lesson": true, "word": true})
	s.session.DeleteWord()
	check("word deleted", map[string]bool{"lesson": true})
	s.deleteLesson()
	s.deleteLesson()
	check("no lesson", nil)
}

func TestTypingLessonNumberLeavesOtherPointsAlone(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.Book.Lessons[0].Lesson = 3
	ws.Grammar.Points[0].Lesson = 3
	ws.AddGrammarPoint(1)
	s := newTestStudio(ws)
	points := func() [2]int { return [2]int{ws.Grammar.Points[0].Lesson, ws.Grammar.Points[1].Lesson} }

	s.lessonNumber.Set("1")
	s.lessonNumber.Set("12")
	if ws.Book.Lessons[0].Lesson != 12 || points() != [2]int{12, 1} {
		t.Fatalf("lesson %d, points in %v, want 12 and [12 1]", ws.Book.Lessons[0].Lesson, points())
	}

	s.grammarSelect.Set(s.grammarRows.Get()[1])
	s.session.MovePointHere()
	s.lessonNumber.Set("4")
	if points() != [2]int{4, 4} {
		t.Fatalf("points in %v after moving one in, want [4 4]", points())
	}
}
