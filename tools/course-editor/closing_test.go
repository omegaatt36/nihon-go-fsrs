package main

import (
	"os"
	"runtime"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func newTestStudio(ws *editor.Workspace) *studio {
	return newStudio(nil, editor.NewSession(ws, nil, editor.Folder{}), flexokiFamily(), false, "", nil, nil)
}

func TestCloseWithoutChangesAsksNothing(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.ask = func(question) string {
		t.Error("asked about changes that do not exist")
		return ""
	}
	if !s.allowClose(func() { t.Error("closed a second time") }) {
		t.Fatal("a clean workspace blocked closing")
	}
}

func TestCloseWithChangesWaitsForTheAnswer(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.words.cell(0, 2).Set("edited")

	asked := make(chan string)
	answer := make(chan string)
	s.ask = func(q question) string {
		asked <- q.message
		return <-answer
	}
	closed := make(chan struct{})
	proceed := func() { close(closed) }

	if s.allowClose(proceed) {
		t.Fatal("closed with unsaved changes")
	}
	if got := <-asked; got != "Discard unsaved course changes?" {
		t.Fatalf("asked %q, want the course only", got)
	}
	if s.allowClose(proceed) {
		t.Fatal("a second attempt closed while the question was open")
	}
	answer <- discard
	<-closed
	if !s.allowClose(func() { t.Error("asked again after the answer") }) {
		t.Fatal("quitting after the confirmed close was blocked")
	}
}

func TestCancelledCloseAsksAgainNextTime(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.grammarNote.Set("edited")

	answers := make(chan string)
	s.ask = func(question) string { return <-answers }
	if s.allowClose(func() { t.Error("closed after Cancel") }) {
		t.Fatal("closed with unsaved changes")
	}
	answers <- ""
	waitForAnswer(s)

	closed := make(chan struct{})
	if s.allowClose(func() { close(closed) }) {
		t.Fatal("a cancelled close counted as confirmed")
	}
	answers <- discard
	<-closed
}

func TestEverySignalAsksToQuit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a process cannot interrupt itself on Windows")
	}
	self, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	quits := make(chan struct{})
	quitOnSignals(func() { quits <- struct{}{} })
	for range 3 {
		if err := self.Signal(os.Interrupt); err != nil {
			t.Fatal(err)
		}
		<-quits
	}
}

func waitForAnswer(s *studio) {
	for {
		s.closeMu.Lock()
		asking := s.closeAsking
		s.closeMu.Unlock()
		if !asking {
			return
		}
		runtime.Gosched()
	}
}
