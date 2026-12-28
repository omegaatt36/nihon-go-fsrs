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
	if !s.leaveBook(true, true) {
		return nil
	}
	s.session.OpenFolder(editor.Folder{}, editor.NewTemplateWorkspace())
	s.opened("Loaded original synthetic sample workspace (in memory).", true)
	return nil
}

const (
	keepDraft = "Keep Draft"
	discard   = "Discard"
	replace   = "Replace"
)

func unsavedParts(v *editor.View, course, grammar bool) string {
	switch course, grammar = course && v.DirtyCourse, grammar && v.DirtyGrammar; {
	case course && grammar:
		return "course and grammar"
	case course:
		return "course"
	case grammar:
		return "grammar"
	}
	return ""
}

func (s *studio) leaveBook(course, grammar bool) bool {
	v := s.session.View()
	parts := unsavedParts(v, course, grammar)
	if parts == "" {
		return true
	}
	q := question{title: "Unsaved Changes", message: "Discard unsaved " + parts + " changes?", choices: []string{discard}}
	if s.drafts.store != nil {
		q.message = "Keep the unsaved " + parts + " changes as a draft? They come back when you open this book again."
		q.choices = []string{keepDraft, discard}
	}
	var err error
	switch s.ask(q) {
	case keepDraft:
		err = s.drafts.keepNow()
	case discard:
		err = s.drafts.discard(v.DraftName())
	default:
		return false
	}
	if err != nil {
		s.draftFailed(err)
	}
	return err == nil
}

func (s *studio) draftFailed(err error) { s.statusText.Set("Draft failed: " + err.Error()) }

func (s *studio) opened(status string, withGrammar bool) {
	draft, err := s.drafts.restore(withGrammar)
	switch {
	case err != nil:
		s.draftFailed(err)
	case draft != nil:
		s.statusText.Set("Restored unsaved changes from " + draft.KeptAt.Local().Format("Jan 2, 15:04") + ". Undo returns to the file.")
	default:
		s.statusText.Set(status)
	}
}

func (s *studio) switchFolderBook(key string) {
	defer func() { s.selectedBook.Set(s.session.View().Folder.Active) }()
	if !s.fileMu.TryLock() {
		return
	}
	defer s.fileMu.Unlock()
	books := s.session.View().Folder.Books
	i := slices.IndexFunc(books, func(b editor.BookSlot) bool { return b.Key == key })
	if i < 0 {
		return
	}
	ws, err := loadInitialWorkspace(books[i].CoursePath, books[i].GrammarPath)
	if err != nil {
		s.statusText.Set("Open book failed: " + err.Error())
		return
	}
	if !s.leaveBook(true, true) {
		return
	}
	s.session.Open(ws, key)
	s.opened("Opened book: "+books[i].Label, true)
}

func (s *studio) openFolderDialog() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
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
	if !s.leaveBook(true, true) {
		return nil
	}
	s.session.OpenFolder(editor.Folder{Dir: dir, Books: slots, Active: slots[0].Key}, ws)
	status := fmt.Sprintf("Opened folder: %s (%d book(s))", dir, len(slots))
	if scanErr != nil {
		status = scanErr.Error()
	}
	s.opened(status, true)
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
	defer s.afterSave(ws.DraftName())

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

func (s *studio) afterSave(draftName string) {
	if err := errors.Join(
		s.drafts.discard(draftName),
		s.drafts.discard(s.session.View().DraftName()),
		s.drafts.keepNow(),
	); err != nil {
		s.draftFailed(err)
	}
	if err := s.session.RescanFolder(); err != nil {
		s.statusText.Set("Scan folder failed: " + err.Error())
	}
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
	if s.ask(question{
		title:   "File Changed on Disk",
		message: filepath.Base(path) + " was changed by another program after you opened it. Replace it with your version?",
		choices: []string{replace},
	}) != replace {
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
	if !s.leaveBook(true, !keepGrammar) {
		return
	}
	if keepGrammar && !v.DirtyCourse {
		if err := s.drafts.discard(v.DraftName()); err != nil {
			s.draftFailed(err)
			return
		}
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
	s.opened("Opened course: "+path, !keepGrammar)
}

func (s *studio) openGrammarDialog() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	if parts := unsavedParts(s.session.View(), false, true); parts != "" &&
		s.ask(question{title: "Unsaved Changes", message: "Discard unsaved grammar changes?", choices: []string{discard}}) != discard {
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
