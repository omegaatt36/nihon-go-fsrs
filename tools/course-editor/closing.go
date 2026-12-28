package main

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func (s *studio) allowClose(proceed func()) bool {
	s.closeMu.Lock()
	defer s.closeMu.Unlock()
	if s.closeConfirmed || !s.session.View().Dirty() {
		return true
	}
	if s.closeAsking {
		return false
	}
	s.closeAsking = true
	go func() {
		confirmed := s.confirmDiscardIfDirty(true, true)
		s.closeMu.Lock()
		s.closeAsking = false
		s.closeConfirmed = confirmed
		s.closeMu.Unlock()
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

type question struct {
	title   string
	message string
	confirm string
}

func (s *studio) askInDialog(q question) bool {
	answer := make(chan bool, 1)
	dlg := s.app.Dialog.Question().SetTitle(q.title).SetMessage(q.message)
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	dlg.AddButton(q.confirm).OnClick(func() { answer <- true })
	cancel := dlg.AddButton("Cancel").OnClick(func() { answer <- false })
	dlg.SetCancelButton(cancel)
	dlg.SetDefaultButton(cancel)
	dlg.Show()
	return <-answer
}
