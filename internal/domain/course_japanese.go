package domain

import (
	"fmt"
	"strings"
)

// JapaneseLessonRules checks a Japanese lesson's conjugation forms against
// the verb and adjective drills' form names.
func JapaneseLessonRules(l *CourseFileLesson) error {
	if err := validForms(l.Lesson, "verb_forms", l.VerbForms, func(f string) bool { return VerbForm(f).Valid() }); err != nil {
		return err
	}
	return validForms(l.Lesson, "adjective_forms", l.AdjectiveForms, func(f string) bool { return AdjForm(f).Valid() })
}

// validForms trims forms in place and rejects a name the drills do not know.
func validForms(lesson int, field string, forms []string, valid func(string) bool) error {
	for i, f := range forms {
		forms[i] = strings.TrimSpace(f)
		if !valid(forms[i]) {
			return &CourseFieldError{Field: field, Lesson: lesson, Item: i + 1, detail: fmt.Sprintf("lesson %d %s has unknown form %q", lesson, field, f)}
		}
	}
	return nil
}
