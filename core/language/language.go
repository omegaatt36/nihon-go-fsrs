// Package language describes the language an app teaches: how it is read and spoken, who learns
// it, its course rules, and what the AI features are told.
package language

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// ReadingAid is how the pages show the pronunciation of a word.
type ReadingAid string

const (
	ReadingFurigana ReadingAid = "furigana"
	ReadingIPA      ReadingAid = "ipa"
)

// RubySegment is a piece of text with its reading, which is empty where none is shown.
type RubySegment struct {
	Text    string
	Reading string
}

// SampleWord is a word of a CourseSample with its reading.
type SampleWord struct {
	Text    string
	Reading string
}

// CourseSample holds the words and sentences of the example course on the courses page.
type CourseSample struct {
	I, Student, Book, Water SampleWord
	IAmAStudent             string
	AreYouAStudent          string
	YesIAm                  string
}

// Language is what an app teaches. Target, SpeechVoice and LearnerLanguages are BCP 47 tags; the
// first learner language is the default. Name is the English name, for AI prompts. Greeting is a
// line to open a voice conversation with, which the page suggests; it is optional.
type Language struct {
	Target           string
	Name             string
	LearnerLanguages []string
	Reading          ReadingAid
	SpeechVoice      string
	Greeting         string
	CourseRules      course.LessonRules
	CourseSample     CourseSample
	Tutor            map[string]Tutor
}

// Validate reports everything that is missing or contradictory.
func (l Language) Validate() error {
	var errs []error
	if strings.TrimSpace(l.Target) == "" || strings.TrimSpace(l.SpeechVoice) == "" {
		errs = append(errs, errors.New("study language needs a target and a speech voice"))
	}
	if strings.TrimSpace(l.Name) == "" {
		errs = append(errs, errors.New("study language needs an English name"))
	}
	if len(l.LearnerLanguages) == 0 {
		errs = append(errs, errors.New("study language needs at least one learner language"))
	}
	for i, tag := range l.LearnerLanguages {
		if strings.TrimSpace(tag) == "" {
			errs = append(errs, fmt.Errorf("study language learner language %d is empty", i+1))
		}
	}
	if slices.Contains(l.LearnerLanguages, l.Target) {
		errs = append(errs, fmt.Errorf("study language %q cannot also be a learner language", l.Target))
	}
	if l.Reading != ReadingFurigana && l.Reading != ReadingIPA {
		errs = append(errs, fmt.Errorf("study language has unknown reading aid %q", l.Reading))
	}
	if !l.CourseSample.complete() {
		errs = append(errs, errors.New("study language needs every word and sentence of the course sample"))
	}
	errs = append(errs, l.validateTutor())
	return errors.Join(errs...)
}

func (s CourseSample) complete() bool {
	return !slices.Contains([]string{
		s.I.Text, s.I.Reading, s.Student.Text, s.Student.Reading, s.Book.Text, s.Book.Reading, s.Water.Text, s.Water.Reading,
		s.IAmAStudent, s.AreYouAStudent, s.YesIAm,
	}, "")
}
