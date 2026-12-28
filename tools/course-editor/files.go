package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func (s *studio) resetToSampleAction() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	if !s.confirmDiscardIfDirty(true, true) {
		return nil
	}
	s.mu.Lock()
	s.ws = editor.NewTemplateWorkspace()
	s.folderBooks = nil
	s.folderDir = ""
	s.activeBookKey = ""
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	s.statusText.Set("Loaded original synthetic sample workspace (in memory).")
	return nil
}

func (s *studio) syncFolderOptions() {
	s.mu.Lock()
	slots := append([]editor.BookSlot(nil), s.folderBooks...)
	activeKey := s.activeBookKey
	s.mu.Unlock()

	opts := make([]fluidui.SelectOption, 0, len(slots))
	for _, slot := range slots {
		opts = append(opts, fluidui.SelectOption{Value: slot.Key, Label: slot.Label})
	}
	s.hasFolderBooks.Set(len(opts) > 0)
	s.bookOptions.Set(opts)
	s.selectedBook.Set(activeKey)
}

func (s *studio) refreshFileStatus() {
	s.mu.Lock()
	coursePath := s.ws.CoursePath
	grammarPath := s.ws.GrammarPath
	dirtyC := s.ws.DirtyCourse
	dirtyG := s.ws.DirtyGrammar
	s.mu.Unlock()
	s.fileInfoText.Set(fmt.Sprintf("Course: %s%s | Grammar: %s%s",
		displayPath(coursePath, "unsaved sample"), dirtyStar(dirtyC),
		displayPath(grammarPath, "none"), dirtyStar(dirtyG)))
	s.updateWindowTitle()
}

func (s *studio) updateWindowTitle() {
	if s.win == nil {
		return
	}
	s.mu.Lock()
	book := s.ws.Book.Book
	dirty := s.ws.DirtyCourse || s.ws.DirtyGrammar
	s.mu.Unlock()
	title := windowTitleBase
	if strings.TrimSpace(book) != "" {
		title = book
		if dirty {
			title += "*"
		}
		title += " — " + windowTitleBase
	}
	s.win.SetTitle(title)
}

func (s *studio) confirmDiscardIfDirty(checkCourse, checkGrammar bool) bool {
	s.mu.Lock()
	dc := checkCourse && s.ws.DirtyCourse
	dg := checkGrammar && s.ws.DirtyGrammar
	s.mu.Unlock()
	if !dc && !dg {
		return true
	}
	var parts []string
	if dc {
		parts = append(parts, "course")
	}
	if dg {
		parts = append(parts, "grammar")
	}
	return s.ask(question{
		title:   "Unsaved Changes",
		message: "Discard unsaved " + strings.Join(parts, " and ") + " changes?",
		confirm: "Discard",
	})
}

func (s *studio) switchFolderBook(key string) {
	if !s.fileMu.TryLock() {
		s.syncFolderOptions()
		return
	}
	defer s.fileMu.Unlock()
	s.mu.Lock()
	prevKey := s.activeBookKey
	var target *editor.BookSlot
	for i := range s.folderBooks {
		if s.folderBooks[i].Key == key {
			cp := s.folderBooks[i]
			target = &cp
			break
		}
	}
	s.mu.Unlock()
	if target == nil {
		return
	}
	if !s.confirmDiscardIfDirty(true, true) {
		s.setLoading(true)
		s.selectedBook.Set(prevKey)
		s.setLoading(false)
		return
	}
	ws, err := loadInitialWorkspace(target.CoursePath, target.GrammarPath)
	if err != nil {
		s.statusText.Set("Open book failed: " + err.Error())
		s.setLoading(true)
		s.selectedBook.Set(prevKey)
		s.setLoading(false)
		return
	}
	s.mu.Lock()
	s.ws = ws
	s.activeBookKey = target.Key
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncAllFromWorkspace()
	s.statusText.Set("Opened book: " + target.Label)
}

func (s *studio) openFolderDialog() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	if !s.confirmDiscardIfDirty(true, true) {
		return nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Course Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false)
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	dir, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open folder failed: " + err.Error())
		return nil
	}
	if dir == "" {
		return nil
	}
	slots, scanErr := editor.ScanCourseDir(dir)
	if len(slots) == 0 {
		s.statusText.Set("Scan folder failed: " + scanErr.Error())
		return nil
	}
	ws, err := loadInitialWorkspace(slots[0].CoursePath, slots[0].GrammarPath)
	if err != nil {
		s.statusText.Set("Load first book failed: " + err.Error())
		return nil
	}
	s.mu.Lock()
	s.folderDir = dir
	s.folderBooks = slots
	s.activeBookKey = slots[0].Key
	s.ws = ws
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	if scanErr != nil {
		s.statusText.Set(scanErr.Error())
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Opened folder: %s (%d book(s))", dir, len(slots)))
	return nil
}

func (s *studio) saveAllShortcut() {
	_ = s.saveAllAction()
}

func (s *studio) saveAllAction() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	s.mu.Lock()
	ws := s.ws.Snapshot()
	s.mu.Unlock()
	saveCourse := ws.DirtyCourse || ws.ImportOnly || (!ws.DirtyGrammar && ws.CoursePath == "")
	saveGrammar := ws.DirtyGrammar || (len(ws.Grammar.Points) > 0 && ws.GrammarPath == "" && saveCourse)
	if !saveCourse && !saveGrammar {
		s.statusText.Set("No unsaved changes.")
		return nil
	}
	defer s.rescanFolder()

	var saved []string
	if saveCourse {
		name, ok, err := s.saveCourseFile(&ws)
		if err != nil {
			s.statusText.Set("Save course failed: " + err.Error())
			return nil
		}
		if !ok {
			s.statusText.Set("Save cancelled.")
			return nil
		}
		saved = append(saved, name)
	}
	if saveGrammar {
		name, ok, err := s.saveGrammarFile(&ws)
		if err != nil {
			status := "Save grammar failed: " + err.Error()
			if len(saved) > 0 {
				status = "Saved " + saved[0] + ". " + status
			}
			s.statusText.Set(status)
			return nil
		}
		if !ok {
			s.statusText.Set("Grammar save cancelled.")
			return nil
		}
		saved = append(saved, name)
	}
	s.statusText.Set("Saved " + strings.Join(saved, " & "))
	return nil
}

func (s *studio) rescanFolder() {
	s.mu.Lock()
	dir, coursePath, grammarPath := s.folderDir, s.ws.CoursePath, s.ws.GrammarPath
	s.mu.Unlock()
	if dir == "" {
		return
	}
	slots, err := editor.ScanCourseDir(dir)
	if len(slots) == 0 {
		s.statusText.Set("Scan folder failed: " + err.Error())
		return
	}
	editor.RememberGrammar(slots, coursePath, grammarPath)
	s.mu.Lock()
	s.folderBooks = slots
	s.activeBookKey = coursePath
	if slot, ok := editor.FindSlot(slots, coursePath); ok {
		s.activeBookKey = slot.Key
	}
	s.mu.Unlock()
	s.syncFolderOptions()
}

func (s *studio) saveCourseFile(ws *editor.Workspace) (string, bool, error) {
	path := ws.CoursePath
	if path == "" || ws.ImportOnly {
		dlg := s.app.Dialog.SaveFile().
			SetFilename("course.json").
			AddFilter("JSON (*.json)", "*.json")
		if s.win != nil {
			dlg.AttachToWindow(s.win)
		}
		chosen, err := dlg.PromptForSingleSelection()
		if err != nil || chosen == "" {
			return "", false, err
		}
		path = chosen
	}
	if ok, err := s.confirmOverwrite(path, ws.WriteCourse); !ok || err != nil {
		return "", false, err
	}
	s.mu.Lock()
	s.ws.CourseSaved(ws)
	s.mu.Unlock()
	s.refreshFileStatus()
	return filepath.Base(path), true, nil
}

func (s *studio) saveGrammarFile(ws *editor.Workspace) (string, bool, error) {
	path := ws.GrammarPath
	if path == "" {
		s.mu.Lock()
		dir, name := editor.SuggestGrammarFile(s.folderDir, ws.CoursePath)
		s.mu.Unlock()
		dlg := s.app.Dialog.SaveFile().
			SetFilename(name).
			AddFilter("JSON (*.json)", "*.json")
		if dir != "" {
			dlg.SetDirectory(dir)
		}
		if s.win != nil {
			dlg.AttachToWindow(s.win)
		}
		chosen, err := dlg.PromptForSingleSelection()
		if err != nil || chosen == "" {
			return "", false, err
		}
		path = chosen
	}
	if ok, err := s.confirmOverwrite(path, ws.WriteGrammar); !ok || err != nil {
		return "", false, err
	}
	s.mu.Lock()
	s.ws.GrammarSaved(ws)
	s.mu.Unlock()
	s.refreshFileStatus()
	return filepath.Base(path), true, nil
}

func (s *studio) confirmOverwrite(path string, write func(path string, overwrite bool) error) (bool, error) {
	err := write(path, false)
	if !errors.Is(err, editor.ErrChangedOnDisk) {
		return err == nil, err
	}
	if !s.ask(question{
		title:   "File Changed on Disk",
		message: filepath.Base(path) + " was changed by another program after you opened it. Replace it with your version?",
		confirm: "Replace",
	}) {
		return false, nil
	}
	err = write(path, true)
	return err == nil, err
}

func (s *studio) openCourseDialog() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Course File").
		AddFilter("Course files (*.json;*.csv;*.tsv)", "*.json;*.csv;*.tsv")
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open course failed: " + err.Error())
		return nil
	}
	if path == "" {
		return nil
	}
	s.openCourse(path)
	return nil
}

func (s *studio) openCourse(path string) {
	next := &editor.Workspace{}
	if err := next.OpenCourse(path); err != nil {
		s.statusText.Set("Parse course failed: " + err.Error())
		return
	}
	s.mu.Lock()
	slot, inFolder := editor.FindSlot(s.folderBooks, path)
	keepGrammar := s.ws.GrammarBelongsTo(next.Book.Book)
	s.mu.Unlock()

	next.Grammar.Book = next.Book.Book
	if !keepGrammar && slot.GrammarPath != "" {
		if err := next.OpenGrammar(slot.GrammarPath); err != nil {
			s.statusText.Set("Open paired grammar failed: " + err.Error())
			return
		}
	}
	if !s.confirmDiscardIfDirty(true, !keepGrammar) {
		return
	}
	s.mu.Lock()
	if keepGrammar {
		next.KeepGrammar(s.ws)
	}
	s.ws = next
	s.activeBookKey = path
	if inFolder {
		s.activeBookKey = slot.Key
	}
	s.activeLessonIdx = 0
	s.mu.Unlock()
	s.syncFolderOptions()
	s.syncAllFromWorkspace()
	s.statusText.Set("Opened course: " + path)
}

func (s *studio) openGrammarDialog() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	if !s.confirmDiscardIfDirty(false, true) {
		return nil
	}
	dlg := s.app.Dialog.OpenFile().
		SetTitle("Open Grammar JSON").
		AddFilter("JSON (*.json)", "*.json")
	if s.win != nil {
		dlg.AttachToWindow(s.win)
	}
	path, err := dlg.PromptForSingleSelection()
	if err != nil {
		s.statusText.Set("Open grammar failed: " + err.Error())
		return nil
	}
	if path == "" {
		return nil
	}
	s.mu.Lock()
	if err := s.ws.OpenGrammar(path); err != nil {
		s.mu.Unlock()
		s.statusText.Set("Parse grammar failed: " + err.Error())
		return nil
	}
	book := s.ws.Grammar.Book
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()
	s.setLoading(true)
	s.grammarBook.Set(book)
	s.setLoading(false)
	s.syncActiveGrammar()
	s.statusText.Set("Opened grammar: " + path)
	return nil
}
