// Package jpcourse holds Japanese-specific course validation rules and
// word-order chunking shared by the server and external course tooling.
package jpcourse

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// VerbForms lists every verb conjugation form name accepted in course files,
// in teaching order.
var VerbForms = []string{
	"masu", "te", "ta", "nai",
	"potential", "volitional", "conditional", "passive", "causative",
}

// AdjForms lists every adjective conjugation form name accepted in course
// files, in teaching order.
var AdjForms = []string{
	"negative", "past", "past_negative", "te", "adverb", "conditional",
}

// ValidVerbForm reports whether form is a recognized verb conjugation name.
func ValidVerbForm(form string) bool {
	return slices.Contains(VerbForms, form)
}

// ValidAdjForm reports whether form is a recognized adjective conjugation name.
func ValidAdjForm(form string) bool {
	return slices.Contains(AdjForms, form)
}

// LessonRules trims and checks a Japanese lesson's conjugation forms against
// the verb and adjective drills' form names.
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

// IsPureKana reports whether s is non-empty and contains only hiragana,
// katakana or the prolonged sound mark ー.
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

// IsKanaWord reports whether s is non-empty and consists entirely of hiragana.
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
