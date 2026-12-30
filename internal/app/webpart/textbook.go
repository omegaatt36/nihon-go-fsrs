package webpart

import "github.com/omegaatt36/nihon-go-fsrs/core/course"

type Textbook struct {
	Build     func(course.Import) course.Course
	Notes     func(c course.Course, lesson int) []GrammarNote
	WordAudio func(course.Entry) WordAudio
	LineAudio func(text string) string
}

func (t Textbook) WithDefaults() Textbook {
	if t.Build == nil {
		t.Build = func(in course.Import) course.Course {
			return course.Build(in, func(course.FileWord) string { return "" })
		}
	}
	if t.Notes == nil {
		t.Notes = func(course.Course, int) []GrammarNote { return nil }
	}
	if t.WordAudio == nil {
		t.WordAudio = func(course.Entry) WordAudio { return WordAudio{} }
	}
	if t.LineAudio == nil {
		t.LineAudio = func(string) string { return "" }
	}
	return t
}

type GrammarNote struct {
	Key      string
	Title    string
	Pattern  string
	Note     string
	Examples []NoteExample
}

type NoteExample struct {
	Target  string
	Meaning string
	Audio   string
}

type WordAudio struct {
	Audio          string
	PitchDemoAudio string
	PitchDemoText  string
}

type LessonPart struct {
	Step      string
	Keys      func(c course.Course, lesson int) []string
	Direction string
	Goal      int
	Optional  bool
	Questions int
}

const StepOrder = "order"

type Contents struct {
	Words   int
	Kanji   int
	Grammar int
}
