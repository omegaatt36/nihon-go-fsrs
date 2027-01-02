package webpart

import "github.com/omegaatt36/nihon-go-fsrs/core/course"

// Textbook is what the course pages need from the language.
type Textbook struct {
	// Build makes a course of an imported file.
	Build func(course.Import) course.Course
	// Notes are a lesson's grammar notes.
	Notes func(c course.Course, lesson int) []GrammarNote
	// WordAudio is the recording of an entry, and LineAudio that of a sentence.
	WordAudio func(course.Entry) WordAudio
	LineAudio func(text string) string
	// Cut lists the sentences of the lessons up to through, or of that lesson only, in the pieces
	// the word-order drill shuffles, without the ones that do not suit it. When it is nil,
	// sentences are cut at their spaces.
	Cut func(c course.Course, through int, only bool) []course.CutSentence
	// Forms lists the ways a sentence may write a word of the course, the word itself included,
	// for the drill that leaves it out. Spellings no sentence uses do no harm. When it is nil,
	// only the word itself counts.
	Forms func(word string) []course.WordForm
}

// WithDefaults fills in what a language without grammar notes, recordings and cuts of its own needs.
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
	if t.Cut == nil {
		t.Cut = course.WordCutter{}.Cut
	}
	if t.Forms == nil {
		t.Forms = func(word string) []course.WordForm { return []course.WordForm{{Text: word}} }
	}
	return t
}

// GrammarNote explains one grammar point of a lesson.
type GrammarNote struct {
	Key      string
	Title    string
	Pattern  string
	Note     string
	Examples []NoteExample
}

// NoteExample is a sentence under a grammar note.
type NoteExample struct {
	Target  string
	Meaning string
	Audio   string
}

// WordAudio is a word's recording, and one of the word in a phrase that shows its pitch.
type WordAudio struct {
	Audio          string
	PitchDemoAudio string
	PitchDemoText  string
}

// LessonPart is what a drill practises in a lesson.
type LessonPart struct {
	// Step names the step on the lesson path.
	Step string
	// Keys lists the items of each lesson of a course.
	Keys      func(c course.Course) func(lesson int) []string
	Direction string
	// Goal is how many of them the step asks for in a day.
	Goal int
	// Optional puts the step after the others, and the day is done without it.
	Optional bool
	// Questions is the most a lesson check asks of this drill.
	Questions int
}

// Contents counts what the app ships, for the about page.
type Contents struct {
	Words   int
	Kanji   int
	Grammar int
}
