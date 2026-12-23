package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// ReadingAid names how the app shows how target-language text is read.
type ReadingAid string

const (
	// ReadingFurigana writes kana readings over kanji.
	ReadingFurigana ReadingAid = "furigana"
	// ReadingIPA writes a pronunciation in the International Phonetic Alphabet.
	ReadingIPA ReadingAid = "ipa"
)

// StudyLanguage is what one deployment teaches and in which languages it
// explains. The server takes it at startup and the web app reads it from its
// bootstrap response. Language tags are BCP 47.
type StudyLanguage struct {
	// Target is the language being learned.
	Target string
	// Name is the target language's English name, as AI assistants read it.
	Name string
	// LearnerLanguages are the interface and translation languages the
	// deployment offers; the first is the default.
	LearnerLanguages []string
	Reading          ReadingAid
	// SpeechVoice is the voice speech synthesis and speech recognition use
	// for target-language text.
	SpeechVoice string
	// CourseRules adds the language's own checks to course files; nil
	// leaves only the checks every language shares.
	CourseRules course.LessonRules
	// Tutor holds the AI features' instructions for each learner language.
	Tutor map[string]TutorInstructions
}

// Japanese is the study language of nihon-go-fsrs.
var Japanese = StudyLanguage{
	Target:           "ja",
	Name:             "Japanese",
	LearnerLanguages: []string{"en", "zh-TW"},
	Reading:          ReadingFurigana,
	SpeechVoice:      "ja-JP",
	CourseRules:      JapaneseLessonRules,
	Tutor:            japaneseTutor,
}

// Validate reports a study language the web app could not show.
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
	errs = append(errs, l.validateTutor())
	return errors.Join(errs...)
}
