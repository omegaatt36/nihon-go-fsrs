// Package jpcourse holds the Japanese rules for textbook courses, shared by the app
// and the course editor so both read a file the same way.
package jpcourse

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

var VerbForms = []string{
	"masu", "te", "ta", "nai",
	"potential", "volitional", "conditional", "passive", "causative",
}

var AdjForms = []string{
	"negative", "past", "past_negative", "te", "adverb", "conditional",
}

func ValidVerbForm(form string) bool {
	return slices.Contains(VerbForms, form)
}

func ValidAdjForm(form string) bool {
	return slices.Contains(AdjForms, form)
}

// LessonRules is the course.LessonRules of Japanese. It trims the form names it
// checks.
func LessonRules(l *course.FileLesson) error {
	if err := validForms(l.Lesson, "verb_forms", l.VerbForms, ValidVerbForm); err != nil {
		return err
	}
	return validForms(l.Lesson, "adjective_forms", l.AdjectiveForms, ValidAdjForm)
}

func validForms(lesson int, field string, forms []string, valid func(string) bool) error {
	for i, f := range forms {
		forms[i] = strings.TrimSpace(f)
		if !valid(forms[i]) {
			return &course.FieldError{
				Field:  field,
				Lesson: lesson,
				Item:   i + 1,
				Detail: fmt.Sprintf("lesson %d %s has unknown form %q", lesson, field, f),
			}
		}
	}
	return nil
}

func IsPureKana(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if (r >= 0x3041 && r <= 0x3096) || (r >= 0x30A1 && r <= 0x30FA) || r == 'ー' {
			continue
		}
		return false
	}
	return true
}

func IsKanaWord(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.Is(unicode.Hiragana, r) {
			return false
		}
	}
	return true
}
