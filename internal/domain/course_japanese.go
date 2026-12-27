package domain

import (
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func JapaneseLessonRules(l *course.FileLesson) error {
	if err := validForms(l.Lesson, "verb_forms", l.VerbForms, func(f string) bool { return VerbForm(f).Valid() }); err != nil {
		return err
	}
	return validForms(l.Lesson, "adjective_forms", l.AdjectiveForms, func(f string) bool { return AdjForm(f).Valid() })
}

func validForms(lesson int, field string, forms []string, valid func(string) bool) error {
	for i, f := range forms {
		forms[i] = strings.TrimSpace(f)
		if !valid(forms[i]) {
			return &course.FieldError{Field: field, Lesson: lesson, Item: i + 1, Detail: fmt.Sprintf("lesson %d %s has unknown form %q", lesson, field, f)}
		}
	}
	return nil
}
