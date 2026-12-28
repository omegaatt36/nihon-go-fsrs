package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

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
	s.session.OpenFolder(editor.Folder{}, editor.NewTemplateWorkspace())
	s.statusText.Set("Loaded original synthetic sample workspace (in memory).")
	return nil
}

func (s *studio) confirmDiscardIfDirty(checkCourse, checkGrammar bool) bool {
	v := s.session.View()
	dc, dg := checkCourse && v.DirtyCourse, checkGrammar && v.DirtyGrammar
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
	defer func() { s.selectedBook.Set(s.session.View().Folder.Active) }()
	if !s.fileMu.TryLock() {
		return
	}
	defer s.fileMu.Unlock()
	books := s.session.View().Folder.Books
	i := slices.IndexFunc(books, func(b editor.BookSlot) bool { return b.Key == key })
	if i < 0 || !s.confirmDiscardIfDirty(true, true) {
		return
	}
	ws, err := loadInitialWorkspace(books[i].CoursePath, books[i].GrammarPath)
	if err != nil {
		s.statusText.Set("Open book failed: " + err.Error())
		return
	}
	s.session.Open(ws, key)
	s.statusText.Set("Opened book: " + books[i].Label)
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
	s.session.OpenFolder(editor.Folder{Dir: dir, Books: slots, Active: slots[0].Key}, ws)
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
	ws := s.session.View().Snapshot()
	saveCourse := ws.DirtyCourse || ws.ImportOnly || (!ws.DirtyGrammar && ws.CoursePath == "")
	saveGrammar := ws.DirtyGrammar || (len(ws.Grammar.Points) > 0 && ws.GrammarPath == "" && saveCourse)
	if !saveCourse && !saveGrammar {
		s.statusText.Set("No unsaved changes.")
		return nil
	}
	defer func() {
		if err := s.session.RescanFolder(); err != nil {
			s.statusText.Set("Scan folder failed: " + err.Error())
		}
	}()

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
	s.session.CourseSaved(ws)
	return filepath.Base(path), true, nil
}

func (s *studio) saveGrammarFile(ws *editor.Workspace) (string, bool, error) {
	path := ws.GrammarPath
	if path == "" {
		dir, name := editor.SuggestGrammarFile(s.session.View().Folder.Dir, ws.CoursePath)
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
	s.session.GrammarSaved(ws)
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
	v := s.session.View()
	slot, inFolder := editor.FindSlot(v.Folder.Books, path)
	keepGrammar := v.GrammarBelongsTo(next.Book.Book)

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
	active := path
	if inFolder {
		active = slot.Key
	}
	if keepGrammar {
		s.session.OpenKeepingGrammar(next, active)
	} else {
		s.session.Open(next, active)
	}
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
	if err := s.session.OpenGrammar(path); err != nil {
		s.statusText.Set("Parse grammar failed: " + err.Error())
		return nil
	}
	s.statusText.Set("Opened grammar: " + path)
	return nil
}
