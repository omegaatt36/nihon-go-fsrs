package editor

import (
	"sync"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func newTestSession() *Session { return NewSession(NewTemplateWorkspace(), nil, Folder{}) }

func setZH(text string) func(*course.FileWord) {
	return func(w *course.FileWord) { w.Meaning = text }
}

func TestViewStaysAsItWasRead(t *testing.T) {
	s := newTestSession()
	before := s.View()
	s.EditWord(s.View().Selection.Word, "zh", setZH("edited"))
	s.DeleteLesson()
	if before.Word().Meaning != "車站" || before.Dirty() || len(before.Grammar.Points) != 1 {
		t.Fatalf("an old view changed: %+v", before.Word())
	}
	if now := s.View(); now.Lesson() != nil || !now.Dirty() {
		t.Fatalf("the new view still has %+v", now.Lesson())
	}
}

func TestSelectionFollowsAddAndDelete(t *testing.T) {
	s := newTestSession()
	s.AddWord()
	if got := s.View().Selection.Word; got != 4 {
		t.Fatalf("selected word %d after adding the fifth", got)
	}
	s.DeleteWord()
	if got := s.View().Selection.Word; got != 3 {
		t.Fatalf("selected word %d after deleting the last", got)
	}
	s.MoveLine(1)
	if v := s.View(); v.Selection.Line != 1 || v.Line().Speaker != "佐藤" {
		t.Fatalf("selected line %d: %+v", v.Selection.Line, v.Line())
	}
	s.AddLesson()
	if v := s.View(); v.Selection.Lesson != 1 || v.Selection.Point != -1 || v.Word() != nil {
		t.Fatalf("a new lesson starts at %+v", v.Selection)
	}
}

func TestSessionTakesEditsFromSeveralGoroutines(t *testing.T) {
	s := newTestSession()
	var wg sync.WaitGroup
	s.Watch(func() { s.View().Report() })
	for range 4 {
		wg.Go(func() {
			for range 10 {
				s.AddWord()
				s.EditWord(s.View().Selection.Word, "zh", setZH("edited"))
			}
		})
	}
	wg.Wait()
	if got := len(s.View().Lesson().Words); got != 44 {
		t.Fatalf("%d words, want 44", got)
	}
}
