package webpart

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestTextbookWithDefaultsNeedsNothingFromTheLanguage(t *testing.T) {
	book := Textbook{}.WithDefaults()
	c := book.Build(course.Import{Book: "Harbor", Lessons: []course.FileLesson{{Lesson: 1, Title: "One", Words: []course.FileWord{{Target: "ship", Meaning: "船"}}}}})
	if len(c.Lessons) != 1 || len(c.Lessons[0].Entries) != 1 || c.Lessons[0].Entries[0].ItemKey != "" {
		t.Fatalf("course = %+v, want its one word unmatched", c)
	}
	if notes := book.Notes(c, 1); len(notes) != 0 {
		t.Errorf("notes = %+v, want none", notes)
	}
	if audio := book.WordAudio(c.Lessons[0].Entries[0]); audio != (WordAudio{}) {
		t.Errorf("word audio = %+v, want none", audio)
	}
	if audio := book.LineAudio("The ship is in the harbor."); audio != "" {
		t.Errorf("line audio = %q, want none", audio)
	}
	if forms := book.Forms("ship"); len(forms) != 1 || forms[0] != (course.WordForm{Text: "ship"}) {
		t.Errorf("forms = %+v, want the word itself", forms)
	}
}

func TestTextbookWithDefaultsKeepsWhatTheLanguageBrings(t *testing.T) {
	book := Textbook{LineAudio: func(string) string { return "ship.mp3" }}.WithDefaults()
	if got := book.LineAudio("ship"); got != "ship.mp3" {
		t.Errorf("line audio = %q, want the language's", got)
	}
}
