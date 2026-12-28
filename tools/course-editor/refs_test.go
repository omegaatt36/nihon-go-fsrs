package main

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func TestTypedLinesKeepTheirShape(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	s.grammarBlanks.Set("(で)\n")
	if got := s.grammarBlanks.Get(); got != "(で)\n" {
		t.Errorf("the box shows %q, want the new line that was just typed", got)
	}
	if got := s.session.View().Point().Blanks; !slices.Equal(got, []string{"(で)"}) {
		t.Errorf("stored blanks %q", got)
	}
	s.session.Open(editor.NewTemplateWorkspace(), "")
	if got := s.grammarBlanks.Get(); got != "(?:駅|本屋)(で)" {
		t.Errorf("the next book shows %q", got)
	}
}

func TestEditTellsOnlyTheFieldsThatChanged(t *testing.T) {
	s := newTestStudio(editor.NewTemplateWorkspace())
	heard, zh := 0, s.words.cell(0, 2)
	stop := zh.Watch(func(string) { heard++ })
	s.words.cell(0, 1).Watch(func(string) { t.Error("kana heard about an edit to zh") })
	zh.Set("火車站")
	zh.Set("火車站")
	if heard != 1 {
		t.Errorf("zh heard %d changes, want 1", heard)
	}
	stop()
	zh.Set("車站")
	if heard != 1 {
		t.Error("zh heard a change after it stopped listening")
	}
}
