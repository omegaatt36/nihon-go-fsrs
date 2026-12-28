package main

import (
	"os"
	"runtime"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func newTestStudio(ws *editor.Workspace) *studio {
	return newStudio(nil, ws, flexokiFamily(), false, "", nil, nil, "", nil)
}

func TestCloseWithoutChangesAsksNothing(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.discardPrompt = func([]string) bool {
		t.Error("asked about changes that do not exist")
		return false
	}
	if !s.allowClose(func() { t.Error("closed a second time") }) {
		t.Fatal("a clean workspace blocked closing")
	}
}

func TestCloseWithChangesWaitsForTheAnswer(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.wordZH.Set("edited")

	asked := make(chan []string)
	answer := make(chan bool)
	s.discardPrompt = func(parts []string) bool {
		asked <- parts
		return <-answer
	}
	closed := make(chan struct{})
	proceed := func() { close(closed) }

	if s.allowClose(proceed) {
		t.Fatal("closed with unsaved changes")
	}
	if parts := <-asked; !slices.Equal(parts, []string{"course"}) {
		t.Fatalf("asked about %v, want the course only", parts)
	}
	if s.allowClose(proceed) {
		t.Fatal("a second attempt closed while the question was open")
	}
	answer <- true
	<-closed
	if !s.allowClose(func() { t.Error("asked again after the answer") }) {
		t.Fatal("quitting after the confirmed close was blocked")
	}
}

func TestCancelledCloseAsksAgainNextTime(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.grammarNote.Set("edited")

	answers := make(chan bool)
	s.discardPrompt = func([]string) bool { return <-answers }
	if s.allowClose(func() { t.Error("closed after Cancel") }) {
		t.Fatal("closed with unsaved changes")
	}
	answers <- false
	waitForAnswer(s)

	closed := make(chan struct{})
	if s.allowClose(func() { close(closed) }) {
		t.Fatal("a cancelled close counted as confirmed")
	}
	answers <- true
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
		s.mu.Lock()
		asking := s.closeAsking
		s.mu.Unlock()
		if !asking {
			return
		}
		runtime.Gosched()
	}
}
