package editor

import (
	"reflect"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

const undoLimit = 100

type Area string

const (
	AreaBook     Area = ""
	AreaLesson   Area = "lesson"
	AreaWords    Area = "words"
	AreaExamples Area = "examples"
	AreaDialogue Area = "dialogue"
	AreaGrammar  Area = "grammar"
)

type Change struct {
	Area  Area
	Field string
}

type contents struct {
	book    course.File
	grammar course.GrammarBookFile
}

type step struct {
	contents
	change Change
	before Selection
	after  Selection
}

type history struct {
	undo   []step
	redo   []step
	typing Change
	saved  struct {
		book    *course.File
		grammar *course.GrammarBookFile
	}
}

func (s *Session) contents() contents {
	snap := s.ws.Snapshot()
	return contents{snap.Book, snap.Grammar}
}

func (s *Session) markSaved() {
	now, saved := s.contents(), &s.history.saved
	saved.book, saved.grammar = nil, nil
	if !s.ws.DirtyCourse {
		saved.book = &now.book
	}
	if !s.ws.DirtyGrammar {
		saved.grammar = &now.grammar
	}
}

func (s *Session) forgetHistory() {
	s.history.undo, s.history.redo = nil, nil
	s.stopTyping()
}

func (s *Session) stopTyping() {
	s.history.typing, s.carried = Change{}, nil
}

func (s *Session) edit(key Change, fn func() bool) {
	s.change(func() bool {
		if key != numberKey {
			s.carried = nil
		}
		h := &s.history
		goesOn := key.Field != "" && key == h.typing
		var last step
		if !goesOn {
			last = step{contents: s.contents(), change: key, before: s.sel}
		}
		if !fn() {
			return false
		}
		if !goesOn {
			h.undo = append(h.undo, last)
			h.undo = slices.Delete(h.undo, 0, max(0, len(h.undo)-undoLimit))
		}
		h.redo, h.typing = nil, key
		n := len(h.undo) - 1
		h.undo[n].after = s.sel
		if goesOn && reflect.DeepEqual(h.undo[n].contents, contents{s.ws.Book, s.ws.Grammar}) {
			h.undo = h.undo[:n]
			h.typing = Change{}
			s.compareWithSaved()
		}
		return true
	})
}

func (s *Session) Undo() (Change, bool) {
	return s.travel(&s.history.undo, &s.history.redo, func(st step) Selection { return st.before })
}

func (s *Session) Redo() (Change, bool) {
	return s.travel(&s.history.redo, &s.history.undo, func(st step) Selection { return st.after })
}

func (s *Session) travel(from, to *[]step, sel func(step) Selection) (change Change, ok bool) {
	s.change(func() bool {
		n := len(*from) - 1
		if n < 0 {
			return false
		}
		target := (*from)[n]
		*from = (*from)[:n]
		*to = append(*to, step{contents: s.contents(), change: target.change, before: target.before, after: target.after})
		s.ws.Book, s.ws.Grammar, s.sel = target.book, target.grammar, sel(target)
		s.stopTyping()
		s.compareWithSaved()
		change, ok = target.change, true
		return true
	})
	return change, ok
}

func (s *Session) compareWithSaved() {
	saved := s.history.saved
	s.ws.DirtyCourse = saved.book == nil || !reflect.DeepEqual(s.ws.Book, *saved.book)
	s.ws.DirtyGrammar = saved.grammar == nil || !reflect.DeepEqual(s.ws.Grammar, *saved.grammar)
}
