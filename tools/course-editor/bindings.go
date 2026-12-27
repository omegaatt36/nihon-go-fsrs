package main

import (
	"strconv"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/fluidui"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func (s *studio) wireWatchers() {
	s.selectedBook.Watch(func(key string) {
		if s.isLoading() || key == "" {
			return
		}
		s.mu.Lock()
		changed := key != s.activeBookKey
		s.mu.Unlock()
		if !changed {
			return
		}
		go s.switchFolderBook(key)
	})
	s.bookTitle.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Book.Book = v
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.bookSeries.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Book.Series = v
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.bookVolume.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		n := 0
		if t := strings.TrimSpace(v); t != "" {
			parsed, err := strconv.Atoi(t)
			if err != nil {
				s.statusText.Set("Invalid volume number: " + t)
				return
			}
			n = parsed
		}
		s.mu.Lock()
		s.ws.Book.Volume = n
		s.ws.DirtyCourse = true
		s.mu.Unlock()
		s.refreshReports()
	})

	s.lessonSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeLessonIdx || r.Index < 0 || r.Index >= len(s.ws.Book.Lessons) {
			s.mu.Unlock()
			return
		}
		s.activeLessonIdx = r.Index
		s.activeWordIdx = 0
		s.activeExampleIdx = 0
		s.activeDialogueIdx = 0
		s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
		s.mu.Unlock()
		s.syncActiveLesson()
	})

	s.lessonNumber.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return
		}
		s.mu.Lock()
		if l := s.activeLessonLocked(); l != nil {
			l.Lesson = parsed
			s.ws.DirtyCourse = true
		}
		s.mu.Unlock()
		s.refreshReports()
	})
	s.lessonTitle.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		if l := s.activeLessonLocked(); l != nil {
			l.Title = v
			s.ws.DirtyCourse = true
		}
		s.mu.Unlock()
		s.refreshReports()
	})
	for _, f := range jpcourse.VerbForms {
		form := f
		s.verbFormProps[form].Watch(func(checked bool) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if l := s.activeLessonLocked(); l != nil && contains(l.VerbForms, form) != checked {
				s.ws.ToggleVerbForm(s.activeLessonIdx, form)
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	for _, f := range jpcourse.AdjForms {
		form := f
		s.adjFormProps[form].Watch(func(checked bool) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if l := s.activeLessonLocked(); l != nil && contains(l.AdjectiveForms, form) != checked {
				s.ws.ToggleAdjForm(s.activeLessonIdx, form)
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}

	s.wordSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeWordIdx {
			s.mu.Unlock()
			return
		}
		s.activeWordIdx = r.Index
		s.mu.Unlock()
		s.syncActiveWord()
	})
	watchWord := func(prop *fluidui.Property[string], apply func(*course.FileWord, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if w := s.activeWordLocked(); w != nil {
				apply(w, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchWord(s.wordJA, func(w *course.FileWord, v string) { w.Target = v })
	watchWord(s.wordKana, func(w *course.FileWord, v string) { w.Reading = v })
	watchWord(s.wordZH, func(w *course.FileWord, v string) { w.Meaning = v })
	watchWord(s.wordPOS, func(w *course.FileWord, v string) { w.POS = v })

	s.exampleSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeExampleIdx {
			s.mu.Unlock()
			return
		}
		s.activeExampleIdx = r.Index
		s.mu.Unlock()
		s.syncActiveExample()
	})
	watchExample := func(prop *fluidui.Property[string], apply func(*course.FileExample, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if e := s.activeExampleLocked(); e != nil {
				apply(e, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchExample(s.exampleJA, func(e *course.FileExample, v string) { e.Target = v })
	watchExample(s.exampleZH, func(e *course.FileExample, v string) { e.Meaning = v })

	s.dialogueSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeDialogueIdx {
			s.mu.Unlock()
			return
		}
		s.activeDialogueIdx = r.Index
		s.mu.Unlock()
		s.syncActiveDialogue()
	})
	watchDialogue := func(prop *fluidui.Property[string], apply func(*course.FileLine, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if d := s.activeDialogueLocked(); d != nil {
				apply(d, v)
				s.ws.DirtyCourse = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchDialogue(s.dialogueSpeaker, func(d *course.FileLine, v string) { d.Speaker = v })
	watchDialogue(s.dialogueJA, func(d *course.FileLine, v string) { d.Target = v })
	watchDialogue(s.dialogueZH, func(d *course.FileLine, v string) { d.Meaning = v })

	s.grammarBook.Watch(func(v string) {
		if s.isLoading() {
			return
		}
		s.mu.Lock()
		s.ws.Grammar.Book = v
		s.ws.DirtyGrammar = true
		s.mu.Unlock()
		s.refreshReports()
	})
	s.grammarSelect.Watch(func(r listRow) {
		if s.isLoading() || r.Key == "" {
			return
		}
		s.mu.Lock()
		if r.Index == s.activeGrammarIdx {
			s.mu.Unlock()
			return
		}
		s.activeGrammarIdx = r.Index
		s.mu.Unlock()
		s.syncActiveGrammar()
	})
	watchGrammar := func(prop *fluidui.Property[string], apply func(*course.GrammarPointDef, string)) {
		prop.Watch(func(v string) {
			if s.isLoading() {
				return
			}
			s.mu.Lock()
			if p := s.activeGrammarLocked(); p != nil {
				apply(p, v)
				s.ws.DirtyGrammar = true
			}
			s.mu.Unlock()
			s.refreshReports()
		})
	}
	watchGrammar(s.grammarKey, func(p *course.GrammarPointDef, v string) { p.Key = v })
	watchGrammar(s.grammarTitle, func(p *course.GrammarPointDef, v string) { p.Title = v })
	watchGrammar(s.grammarPattern, func(p *course.GrammarPointDef, v string) { p.Pattern = v })
	watchGrammar(s.grammarNote, func(p *course.GrammarPointDef, v string) { p.Note = v })
	watchGrammar(s.grammarBlanks, func(p *course.GrammarPointDef, v string) { p.Blanks = splitLines(v) })
	watchGrammar(s.grammarOptions, func(p *course.GrammarPointDef, v string) { p.Options = splitLines(v) })
	watchGrammar(s.grammarAlike, func(p *course.GrammarPointDef, v string) { p.Alike = parseAlikeGroups(v) })

	s.imeSingle.Watch(func(string) { s.updateIMEReport() })
	s.imeMulti.Watch(func(string) { s.updateIMEReport() })
}
