package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/wailsapp/wails/v3/pkg/fluidui"
	"github.com/wailsapp/wails/v3/pkg/fluidui/window"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

func TestToolbarStaysOneLineInTheSmallestWindow(t *testing.T) {
	const lineHeight = 32
	ws := editor.NewTemplateWorkspace()
	ws.CoursePath = strings.Repeat("a long file name ", 10) + ".json"
	s := newTestStudio(ws)
	ui := fluidui.NewUI()
	s.view = &window.View{UI: ui}
	ui.MeasureWidget = func(w *fluidui.Widget) (float64, float64) {
		return float64(utf8.RuneCountInString(w.Text)) * 8, lineHeight
	}
	if err := ui.AddTree(s.buildUI()); err != nil {
		t.Fatal(err)
	}
	ui.Flush()
	if err := ui.Layout(fluidui.Rect{W: minWindowWidth, H: minWindowHeight}); err != nil {
		t.Fatal(err)
	}
	toolbar, ok := ui.Lookup(toolbarID)
	if !ok {
		t.Fatal("no toolbar")
	}
	if toolbar.Bounds.H > 3*lineHeight {
		t.Fatalf("the toolbar is %v high", toolbar.Bounds.H)
	}
}
