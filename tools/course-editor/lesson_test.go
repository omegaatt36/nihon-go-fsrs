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

func TestDeleteLessonAsksAboutItsContents(t *testing.T) {
	ws := editor.NewTemplateWorkspace()
	ws.AddLesson()
	s := newTestStudio(ws)
	var asked []string
	answer := false
	s.ask = func(q question) bool { asked = append(asked, q.message); return answer }

	_ = s.deleteLesson()
	if len(ws.Book.Lessons) != 2 || len(asked) != 1 || !strings.Contains(asked[0], "4 words") || !strings.Contains(asked[0], "1 grammar points") {
		t.Fatalf("%d lessons left, asked %q", len(ws.Book.Lessons), asked)
	}
	answer = true
	_ = s.deleteLesson()
	if len(ws.Book.Lessons) != 1 || len(ws.Grammar.Points) != 0 {
		t.Fatalf("lessons %+v, points %+v", ws.Book.Lessons, ws.Grammar.Points)
	}
	_ = s.deleteLesson()
	if len(ws.Book.Lessons) != 0 || len(asked) != 2 {
		t.Fatalf("asked %q about an empty lesson", asked)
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
	s.moveGrammarPointHere()
	if ws.Grammar.Points[0].Lesson != 2 || s.pointCanMove.Get() {
		t.Fatalf("point is in lesson %d", ws.Grammar.Points[0].Lesson)
	}
}
