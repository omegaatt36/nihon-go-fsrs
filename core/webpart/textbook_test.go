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
	if points := append(book.Grammar.Points(c, 1, true), book.Grammar.BuiltIn("")...); len(points) != 0 {
		t.Errorf("grammar = %+v, want none", points)
	}
	if title, _, ok := book.Grammar.Title("ship"); ok {
		t.Errorf("grammar title = %q, want none", title)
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
	if got := book.Grammar.Audio("point", "ship"); got != "ship.mp3" {
		t.Errorf("grammar audio = %q, want the recording of the line", got)
	}
}
