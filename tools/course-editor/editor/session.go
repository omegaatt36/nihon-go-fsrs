package editor

import (
	"slices"
	"sync"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

var numberKey = Change{AreaLesson, "number"}

type Selection struct {
	Lesson  int
	Word    int
	Example int
	Line    int
	Point   int
}

type Folder struct {
	Dir    string
	Books  []BookSlot
	Active string
}

type Session struct {
	mu       sync.Mutex
	ws       *Workspace
	sel      Selection
	folder   Folder
	vocab    *VocabCatalog
	opened   int
	carried  []int
	history  history
	view     *View
	nextID   int
	watchers map[int]func()
}

func NewSession(ws *Workspace, vocab *VocabCatalog, folder Folder) *Session {
	s := &Session{vocab: vocab, folder: folder, watchers: map[int]func(){}}
	s.open(ws)
	return s
}

func (s *Session) Watch(fn func()) (cancel func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.nextID
	s.nextID++
	s.watchers[id] = fn
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.watchers, id)
	}
}

func (s *Session) change(fn func() bool) {
	s.mu.Lock()
	changed := fn()
	if changed {
		s.view = nil
	}
	s.mu.Unlock()
	if changed {
		s.Notify()
	}
}

func (s *Session) Notify() {
	s.mu.Lock()
	watchers := make([]func(), 0, len(s.watchers))
	for _, w := range s.watchers {
		watchers = append(watchers, w)
	}
	s.mu.Unlock()
	for _, w := range watchers {
		w()
	}
}

func (s *Session) View() *View {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.view == nil {
		folder := s.folder
		folder.Books = slices.Clone(folder.Books)
		s.view = &View{
			Workspace: s.ws.Snapshot(),
			Selection: s.sel,
			Folder:    folder,
			Vocab:     s.vocab,
			Opened:    s.opened,
			CanUndo:   len(s.history.undo) > 0,
			CanRedo:   len(s.history.redo) > 0,
		}
	}
	return s.view
}

func (s *Session) open(ws *Workspace) {
	s.ws = ws
	s.opened++
	s.sel = Selection{Point: -1}
	s.selectLesson(0)
	s.forgetHistory()
	s.markSaved()
}

func (s *Session) Open(ws *Workspace, active string) {
	s.change(func() bool {
		s.open(ws)
		s.folder.Active = active
		return true
	})
}

func (s *Session) OpenKeepingGrammar(ws *Workspace, active string) {
	s.change(func() bool {
		ws.KeepGrammar(s.ws)
		saved := s.history.saved.grammar
		s.open(ws)
		s.history.saved.grammar = saved
		s.folder.Active = active
		return true
	})
}

func (s *Session) OpenFolder(folder Folder, ws *Workspace) {
	s.change(func() bool {
		s.open(ws)
		s.folder = folder
		return true
	})
}

func (s *Session) OpenGrammar(path string) error {
	next := &Workspace{}
	if err := next.OpenGrammar(path); err != nil {
		return err
	}
	s.change(func() bool {
		s.ws.KeepGrammar(next)
		s.forgetHistory()
		s.history.saved.grammar = new(s.contents().grammar)
		s.sel.Point = s.firstPoint()
		return true
	})
	return nil
}

func (s *Session) CourseSaved(saved *Workspace) {
	s.change(func() bool {
		s.ws.CourseSaved(saved)
		s.history.saved.book = &saved.Book
		s.history.typing = Change{}
		return true
	})
}

func (s *Session) GrammarSaved(saved *Workspace) {
	s.change(func() bool {
		s.ws.GrammarSaved(saved)
		s.history.saved.grammar = &saved.Grammar
		s.history.typing = Change{}
		return true
	})
}

func (s *Session) RescanFolder() error {
	v := s.View()
	if v.Folder.Dir == "" {
		return nil
	}
	slots, err := ScanCourseDir(v.Folder.Dir)
	if len(slots) == 0 {
		return err
	}
	RememberGrammar(slots, v.CoursePath, v.GrammarPath)
	active := v.CoursePath
	if slot, ok := FindSlot(slots, v.CoursePath); ok {
		active = slot.Key
	}
	s.change(func() bool {
		s.folder.Books, s.folder.Active = slots, active
		return true
	})
	return nil
}

func (s *Session) choose(target *int, idx int) {
	s.change(func() bool {
		*target = idx
		s.stopTyping()
		return true
	})
}

func (s *Session) SelectWord(idx int)    { s.choose(&s.sel.Word, idx) }
func (s *Session) SelectExample(idx int) { s.choose(&s.sel.Example, idx) }
func (s *Session) SelectLine(idx int)    { s.choose(&s.sel.Line, idx) }
func (s *Session) SelectPoint(idx int)   { s.choose(&s.sel.Point, idx) }

func (s *Session) SelectLesson(idx int) {
	s.change(func() bool {
		if idx < 0 || idx >= len(s.ws.Book.Lessons) || idx == s.sel.Lesson {
			return false
		}
		s.selectLesson(idx)
		s.stopTyping()
		return true
	})
}

func (s *Session) selectLesson(idx int) {
	s.sel = Selection{Lesson: min(idx, len(s.ws.Book.Lessons)-1)}
	s.sel.Point = s.firstPoint()
}

func (s *Session) firstPoint() int {
	l := item(s.ws.Book.Lessons, s.sel.Lesson)
	if l == nil {
		return -1
	}
	return slices.IndexFunc(s.ws.Grammar.Points, func(p course.GrammarPointDef) bool { return p.Lesson == l.Lesson })
}

func (s *Session) EditBook(field string, fn func(*course.File)) {
	s.edit(Change{AreaBook, field}, func() bool {
		fn(&s.ws.Book)
		s.ws.DirtyCourse = true
		return true
	})
}

func (s *Session) EditGrammarBook(title string) {
	s.edit(Change{AreaGrammar, "book"}, func() bool {
		s.ws.Grammar.Book = title
		s.ws.DirtyGrammar = true
		return true
	})
}

func (s *Session) EditLesson(field string, fn func(*course.FileLesson)) {
	s.edit(Change{AreaLesson, field}, func() bool {
		return editItem(s.ws.Book.Lessons, s.sel.Lesson, &s.ws.DirtyCourse, fn)
	})
}

func (s *Session) EditWord(idx int, field string, fn func(*course.FileWord)) {
	if s.View().Selection.Word != idx {
		s.SelectWord(idx)
	}
	s.edit(Change{AreaWords, field}, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		if l == nil || idx > len(l.Words) || idx == len(l.Words) && s.ws.AddWord(s.sel.Lesson) < 0 {
			return false
		}
		return editItem(l.Words, idx, &s.ws.DirtyCourse, fn)
	})
}

func (s *Session) EditExample(field string, fn func(*course.FileExample)) {
	s.edit(Change{AreaExamples, field}, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		return l != nil && editItem(l.Examples, s.sel.Example, &s.ws.DirtyCourse, fn)
	})
}

func (s *Session) EditLine(field string, fn func(*course.FileLine)) {
	s.edit(Change{AreaDialogue, field}, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		return l != nil && editItem(l.Dialogue, s.sel.Line, &s.ws.DirtyCourse, fn)
	})
}

func (s *Session) EditPoint(field string, fn func(*course.GrammarPointDef)) {
	s.edit(Change{AreaGrammar, field}, func() bool {
		return editItem(s.ws.Grammar.Points, s.sel.Point, &s.ws.DirtyGrammar, fn)
	})
}

func editItem[T any](items []T, idx int, dirty *bool, fn func(*T)) bool {
	it := item(items, idx)
	if it == nil {
		return false
	}
	fn(it)
	*dirty = true
	return true
}

func item[T any](items []T, idx int) *T {
	if idx < 0 || idx >= len(items) {
		return nil
	}
	return &items[idx]
}

func (s *Session) RenumberLesson(number int) (err error) {
	s.edit(numberKey, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		if l == nil || l.Lesson == number {
			return false
		}
		if s.carried == nil {
			s.carried = append([]int{}, s.ws.GrammarPointsIn(l.Lesson)...)
		}
		err = s.ws.RenumberLesson(s.sel.Lesson, number, s.carried)
		return err == nil
	})
	return err
}

func (s *Session) AddLesson() {
	s.edit(Change{Area: AreaBook}, func() bool {
		s.selectLesson(s.ws.AddLesson())
		return true
	})
}

func (s *Session) DeleteLesson() (deleted bool) {
	s.edit(Change{Area: AreaBook}, func() bool {
		if deleted = s.ws.DeleteLesson(s.sel.Lesson); deleted {
			s.selectLesson(s.sel.Lesson)
		}
		return deleted
	})
	return deleted
}

func (s *Session) AddWord() { s.add(AreaWords, &s.sel.Word, (*Workspace).AddWord) }

func (s *Session) AddExample() { s.add(AreaExamples, &s.sel.Example, (*Workspace).AddExample) }

func (s *Session) AddLine() { s.add(AreaDialogue, &s.sel.Line, (*Workspace).AddDialogueLine) }

func (s *Session) add(area Area, selected *int, add func(ws *Workspace, lesson int) int) {
	s.edit(Change{Area: area}, func() bool {
		idx := add(s.ws, s.sel.Lesson)
		if idx >= 0 {
			*selected = idx
		}
		return idx >= 0
	})
}

func (s *Session) DeleteWord() {
	s.remove(AreaWords, &s.sel.Word, (*Workspace).DeleteWord, func(l *course.FileLesson) int { return len(l.Words) })
}

func (s *Session) DeleteExample() {
	s.remove(AreaExamples, &s.sel.Example, (*Workspace).DeleteExample, func(l *course.FileLesson) int { return len(l.Examples) })
}

func (s *Session) DeleteLine() {
	s.remove(AreaDialogue, &s.sel.Line, (*Workspace).DeleteDialogueLine, func(l *course.FileLesson) int { return len(l.Dialogue) })
}

func (s *Session) remove(area Area, selected *int, remove func(ws *Workspace, lesson, idx int) bool, left func(*course.FileLesson) int) {
	s.edit(Change{Area: area}, func() bool {
		if !remove(s.ws, s.sel.Lesson, *selected) {
			return false
		}
		*selected = max(0, min(*selected, left(item(s.ws.Book.Lessons, s.sel.Lesson))-1))
		return true
	})
}

func (s *Session) MoveLine(delta int) {
	s.edit(Change{Area: AreaDialogue}, func() (ok bool) {
		s.sel.Line, ok = s.ws.MoveDialogueLine(s.sel.Lesson, s.sel.Line, delta)
		return ok
	})
}

func (s *Session) AddPoint() {
	s.edit(Change{Area: AreaGrammar}, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		if l != nil {
			s.sel.Point = s.ws.AddGrammarPoint(l.Lesson)
		}
		return l != nil
	})
}

func (s *Session) DeletePoint() {
	s.edit(Change{Area: AreaGrammar}, func() bool {
		ok := s.ws.DeleteGrammarPoint(s.sel.Point)
		if ok {
			s.sel.Point = s.firstPoint()
		}
		return ok
	})
}

func (s *Session) MovePointHere() {
	s.edit(Change{Area: AreaGrammar}, func() bool {
		l := item(s.ws.Book.Lessons, s.sel.Lesson)
		return l != nil && s.ws.MoveGrammarPoint(s.sel.Point, l.Lesson)
	})
}

func (s *Session) ToggleVerbForm(form string) {
	s.edit(Change{Area: AreaLesson}, func() bool { return s.ws.ToggleVerbForm(s.sel.Lesson, form) })
}

func (s *Session) ToggleAdjForm(form string) {
	s.edit(Change{Area: AreaLesson}, func() bool { return s.ws.ToggleAdjForm(s.sel.Lesson, form) })
}
