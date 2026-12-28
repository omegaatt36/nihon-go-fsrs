package main

import (
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func (s *studio) allowClose(proceed func()) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closeConfirmed || (!s.ws.DirtyCourse && !s.ws.DirtyGrammar) {
		return true
	}
	if s.closeAsking {
		return false
	}
	s.closeAsking = true
	go func() {
		confirmed := s.confirmDiscardIfDirty(true, true)
		s.mu.Lock()
		s.closeAsking = false
		s.closeConfirmed = confirmed
		s.mu.Unlock()
		if confirmed {
			proceed()
		}
	}()
	return false
}

func (s *studio) onWindowClosing(e *application.WindowEvent) {
	if !s.allowClose(func() { s.win.Close() }) {
		e.Cancel()
	}
}

func (s *studio) shouldQuit() bool {
	return s.allowClose(s.app.Quit)
}

func quitOnSignals(quit func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	go func() {
		for range signals {
			quit()
		}
	}()
}

func (s *studio) askDiscard(parts []string) bool {
	answer := make(chan bool, 1)
	dlg := s.app.Dialog.Question().
		SetTitle("Unsaved Changes").
		SetMessage("Discard unsaved " + strings.Join(parts, " and ") + " changes?")
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	dlg.AddButton("Discard").OnClick(func() { answer <- true })
	cancel := dlg.AddButton("Cancel").OnClick(func() { answer <- false })
	dlg.SetCancelButton(cancel)
	dlg.SetDefaultButton(cancel)
	dlg.Show()
	return <-answer
}
