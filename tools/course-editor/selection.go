package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func (s *studio) isLoading() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loading
}

func (s *studio) setLoading(v bool) {
	s.mu.Lock()
	s.loading = v
	s.mu.Unlock()
}

func (s *studio) activeLessonLocked() *course.FileLesson {
	if s.activeLessonIdx < 0 || s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		return nil
	}
	return &s.ws.Book.Lessons[s.activeLessonIdx]
}

func (s *studio) activeWordLocked() *course.FileWord {
	l := s.activeLessonLocked()
	if l == nil || s.activeWordIdx < 0 || s.activeWordIdx >= len(l.Words) {
		return nil
	}
	return &l.Words[s.activeWordIdx]
}

func (s *studio) activeExampleLocked() *course.FileExample {
	l := s.activeLessonLocked()
	if l == nil || s.activeExampleIdx < 0 || s.activeExampleIdx >= len(l.Examples) {
		return nil
	}
	return &l.Examples[s.activeExampleIdx]
}

func (s *studio) activeDialogueLocked() *course.FileLine {
	l := s.activeLessonLocked()
	if l == nil || s.activeDialogueIdx < 0 || s.activeDialogueIdx >= len(l.Dialogue) {
		return nil
	}
	return &l.Dialogue[s.activeDialogueIdx]
}

func (s *studio) activeGrammarLocked() *course.GrammarPointDef {
	if s.activeGrammarIdx < 0 || s.activeGrammarIdx >= len(s.ws.Grammar.Points) {
		return nil
	}
	return &s.ws.Grammar.Points[s.activeGrammarIdx]
}

func (s *studio) firstGrammarIndexForActiveLessonLocked() int {
	l := s.activeLessonLocked()
	if l == nil {
		return -1
	}
	for i, p := range s.ws.Grammar.Points {
		if p.Lesson == l.Lesson {
			return i
		}
	}
	return -1
}

func (s *studio) syncAllFromWorkspace() {
	s.setLoading(true)
	s.mu.Lock()
	bookTitle := s.ws.Book.Book
	bookSeries := s.ws.Book.Series
	bookVol := ""
	if s.ws.Book.Volume > 0 {
		bookVol = strconv.Itoa(s.ws.Book.Volume)
	}
	grammarBook := s.ws.Grammar.Book
	if len(s.ws.Book.Lessons) == 0 {
		s.activeLessonIdx = -1
	} else if s.activeLessonIdx < 0 || s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		s.activeLessonIdx = 0
	}
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()

	s.bookTitle.Set(bookTitle)
	s.bookSeries.Set(bookSeries)
	s.bookVolume.Set(bookVol)
	s.grammarBook.Set(grammarBook)
	s.setLoading(false)
	s.syncActiveLesson()
}

func (s *studio) syncActiveLesson() {
	s.setLoading(true)
	s.mu.Lock()
	s.numberEdit = nil
	var num, title string
	var verbSet, adjSet []string
	if l := s.activeLessonLocked(); l != nil {
		num = strconv.Itoa(l.Lesson)
		title = l.Title
		verbSet = append([]string(nil), l.VerbForms...)
		adjSet = append([]string(nil), l.AdjectiveForms...)
	}
	s.mu.Unlock()

	s.lessonNumber.Set(num)
	s.showLessonError("")
	s.lessonTitle.Set(title)
	for _, f := range jpcourse.VerbForms {
		s.verbFormProps[f].Set(contains(verbSet, f))
	}
	for _, f := range jpcourse.AdjForms {
		s.adjFormProps[f].Set(contains(adjSet, f))
	}
	s.setLoading(false)

	s.syncActiveWord()
	s.syncActiveExample()
	s.syncActiveDialogue()
	s.syncActiveGrammar()
	s.refreshReports()
}

func (s *studio) syncActiveWord() {
	s.setLoading(true)
	s.mu.Lock()
	var ja, kana, zh, pos string
	if w := s.activeWordLocked(); w != nil {
		ja, kana, zh, pos = w.Target, w.Reading, w.Meaning, w.POS
	}
	s.mu.Unlock()
	s.wordJA.Set(ja)
	s.wordKana.Set(kana)
	s.wordZH.Set(zh)
	s.wordPOS.Set(pos)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveExample() {
	s.setLoading(true)
	s.mu.Lock()
	var ja, zh string
	if e := s.activeExampleLocked(); e != nil {
		ja, zh = e.Target, e.Meaning
	}
	s.mu.Unlock()
	s.exampleJA.Set(ja)
	s.exampleZH.Set(zh)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveDialogue() {
	s.setLoading(true)
	s.mu.Lock()
	var sp, ja, zh string
	if d := s.activeDialogueLocked(); d != nil {
		sp, ja, zh = d.Speaker, d.Target, d.Meaning
	}
	s.mu.Unlock()
	s.dialogueSpeaker.Set(sp)
	s.dialogueJA.Set(ja)
	s.dialogueZH.Set(zh)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) syncActiveGrammar() {
	s.setLoading(true)
	s.mu.Lock()
	s.numberEdit = nil
	var key, title, pattern, note, blanks, options, alike string
	if p := s.activeGrammarLocked(); p != nil {
		key, title, pattern, note = p.Key, p.Title, p.Pattern, p.Note
		blanks = strings.Join(p.Blanks, "\n")
		options = strings.Join(p.Options, "\n")
		alike = formatAlikeGroups(p.Alike)
	}
	s.mu.Unlock()
	s.grammarKey.Set(key)
	s.grammarTitle.Set(title)
	s.grammarPattern.Set(pattern)
	s.grammarNote.Set(note)
	s.grammarBlanks.Set(blanks)
	s.grammarOptions.Set(options)
	s.grammarAlike.Set(alike)
	s.setLoading(false)
	s.refreshReports()
}

func (s *studio) addLesson() {
	s.mu.Lock()
	idx := s.ws.AddLesson()
	s.activeLessonIdx = idx
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = -1
	s.mu.Unlock()
	s.syncActiveLesson()
	s.statusText.Set("Added lesson.")
}

func (s *studio) renumberLesson(text string) {
	number, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		s.showLessonError("Enter a number. The lesson keeps its old one.")
		return
	}
	s.mu.Lock()
	if l := s.activeLessonLocked(); l != nil {
		if s.numberEdit == nil {
			s.numberEdit = &numberEdit{points: s.ws.GrammarPointsIn(l.Lesson)}
		}
		err = s.ws.RenumberLesson(s.activeLessonIdx, number, s.numberEdit.points)
	}
	s.mu.Unlock()
	if err != nil {
		s.showLessonError(err.Error())
		return
	}
	s.showLessonError("")
	s.refreshReports()
}

func (s *studio) showLessonError(message string) {
	s.lessonError.Set(message)
	s.lessonInvalid.Set(message != "")
}

func (s *studio) deleteLesson() error {
	if !s.fileMu.TryLock() {
		s.statusText.Set("File operation in progress. Try again when it finishes.")
		return nil
	}
	defer s.fileMu.Unlock()
	s.mu.Lock()
	idx := s.activeLessonIdx
	l := s.activeLessonLocked()
	if l == nil {
		s.mu.Unlock()
		return nil
	}
	number, points := l.Lesson, len(s.ws.GrammarPointsIn(l.Lesson))
	contents := len(l.Words) + len(l.Examples) + len(l.Dialogue) + points
	message := fmt.Sprintf("Delete lesson %d with its %d words, %d examples, %d dialogue lines and %d grammar points?",
		number, len(l.Words), len(l.Examples), len(l.Dialogue), points)
	s.mu.Unlock()
	if contents > 0 && !s.ask(question{title: "Delete Lesson", message: message, confirm: "Delete"}) {
		return nil
	}
	s.mu.Lock()
	if s.activeLessonIdx != idx || !s.ws.DeleteLesson(idx) {
		s.mu.Unlock()
		return nil
	}
	if s.activeLessonIdx >= len(s.ws.Book.Lessons) {
		s.activeLessonIdx = len(s.ws.Book.Lessons) - 1
	}
	s.activeWordIdx = 0
	s.activeExampleIdx = 0
	s.activeDialogueIdx = 0
	s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	s.mu.Unlock()
	s.syncActiveLesson()
	s.statusText.Set(fmt.Sprintf("Deleted lesson %d.", number))
	return nil
}

func (s *studio) addWord() {
	s.mu.Lock()
	idx := s.ws.AddWord(s.activeLessonIdx)
	if idx >= 0 {
		s.activeWordIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveWord()
}

func (s *studio) deleteWord() {
	s.mu.Lock()
	if s.ws.DeleteWord(s.activeLessonIdx, s.activeWordIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeWordIdx >= len(l.Words) {
			s.activeWordIdx = max(0, len(l.Words)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveWord()
}

func (s *studio) addExample() {
	s.mu.Lock()
	idx := s.ws.AddExample(s.activeLessonIdx)
	if idx >= 0 {
		s.activeExampleIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveExample()
}

func (s *studio) deleteExample() {
	s.mu.Lock()
	if s.ws.DeleteExample(s.activeLessonIdx, s.activeExampleIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeExampleIdx >= len(l.Examples) {
			s.activeExampleIdx = max(0, len(l.Examples)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveExample()
}

func (s *studio) addDialogueLine() {
	s.mu.Lock()
	idx := s.ws.AddDialogueLine(s.activeLessonIdx)
	if idx >= 0 {
		s.activeDialogueIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) deleteDialogueLine() {
	s.mu.Lock()
	if s.ws.DeleteDialogueLine(s.activeLessonIdx, s.activeDialogueIdx) {
		if l := s.activeLessonLocked(); l != nil && s.activeDialogueIdx >= len(l.Dialogue) {
			s.activeDialogueIdx = max(0, len(l.Dialogue)-1)
		}
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) moveDialogueLine(delta int) {
	s.mu.Lock()
	if idx, ok := s.ws.MoveDialogueLine(s.activeLessonIdx, s.activeDialogueIdx, delta); ok {
		s.activeDialogueIdx = idx
	}
	s.mu.Unlock()
	s.syncActiveDialogue()
}

func (s *studio) addGrammarPoint() {
	s.mu.Lock()
	l := s.activeLessonLocked()
	if l == nil {
		s.mu.Unlock()
		return
	}
	idx := s.ws.AddGrammarPoint(l.Lesson)
	s.activeGrammarIdx = idx
	gBook := s.ws.Grammar.Book
	s.mu.Unlock()
	s.setLoading(true)
	s.grammarBook.Set(gBook)
	s.setLoading(false)
	s.syncActiveGrammar()
}

func (s *studio) deleteGrammarPoint() {
	s.mu.Lock()
	if s.ws.DeleteGrammarPoint(s.activeGrammarIdx) {
		s.activeGrammarIdx = s.firstGrammarIndexForActiveLessonLocked()
	}
	s.mu.Unlock()
	s.syncActiveGrammar()
}

func (s *studio) moveGrammarPointHere() {
	s.mu.Lock()
	if l := s.activeLessonLocked(); l != nil {
		s.ws.MoveGrammarPoint(s.activeGrammarIdx, l.Lesson)
	}
	s.mu.Unlock()
	s.syncActiveGrammar()
}
