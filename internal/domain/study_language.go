package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type ReadingAid string

const (
	ReadingFurigana ReadingAid = "furigana"
	ReadingIPA      ReadingAid = "ipa"
)

type SampleWord struct {
	Text    string
	Reading string
}

type CourseSample struct {
	I, Student, Book, Water SampleWord
	IAmAStudent             string
	AreYouAStudent          string
	YesIAm                  string
}

type StudyLanguage struct {
	Target           string
	Name             string
	LearnerLanguages []string
	Reading          ReadingAid
	SpeechVoice      string
	CourseRules      course.LessonRules
	CourseSample     CourseSample
	Tutor            map[string]TutorInstructions
}

var Japanese = StudyLanguage{
	Target:           "ja",
	Name:             "Japanese",
	LearnerLanguages: []string{"en", "zh-TW"},
	Reading:          ReadingFurigana,
	SpeechVoice:      "ja-JP",
	CourseRules:      jpcourse.LessonRules,
	CourseSample: CourseSample{
		I: SampleWord{"私", "わたし"}, Student: SampleWord{"学生", "がくせい"}, Book: SampleWord{"本", "ほん"}, Water: SampleWord{"水", "みず"},
		IAmAStudent: "私は学生です。", AreYouAStudent: "学生ですか。", YesIAm: "はい、学生です。",
	},
	Tutor: japaneseTutor,
}

func (l StudyLanguage) Validate() error {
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
