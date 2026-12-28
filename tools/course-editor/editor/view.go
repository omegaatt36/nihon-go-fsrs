package editor

import (
	"sync"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

type View struct {
	Workspace
	Selection Selection
	Folder    Folder
	Vocab     *VocabCatalog
	Opened    int
	CanUndo   bool
	CanRedo   bool

	validate sync.Once
	report   BookReport
}

func (v *View) Report() BookReport {
	v.validate.Do(func() { v.report = Validate(v.Book, v.Grammar, v.Vocab) })
	return v.report
}

func (v *View) Dirty() bool { return v.DirtyCourse || v.DirtyGrammar }

func (v *View) Lesson() *course.FileLesson { return item(v.Book.Lessons, v.Selection.Lesson) }

func (v *View) LessonReport() *LessonReport { return item(v.Report().Lessons, v.Selection.Lesson) }

func (v *View) Word() *course.FileWord { return v.WordAt(v.Selection.Word) }

func (v *View) WordAt(idx int) *course.FileWord {
	if l := v.Lesson(); l != nil {
		return item(l.Words, idx)
	}
	return nil
}

func (v *View) Example() *course.FileExample {
	if l := v.Lesson(); l != nil {
		return item(l.Examples, v.Selection.Example)
	}
	return nil
}

func (v *View) Line() *course.FileLine {
	if l := v.Lesson(); l != nil {
		return item(l.Dialogue, v.Selection.Line)
	}
	return nil
}

func (v *View) Point() *course.GrammarPointDef { return item(v.Grammar.Points, v.Selection.Point) }
