package domain

import (
	"errors"
	"strings"
	"testing"
)

// The structure checks are the same for every language; only the lesson
// rules passed in decide whether a Japanese conjugation form is required to
// be one the drills know.
func TestParseCourseForSeparatesLanguageRules(t *testing.T) {
	const file = `{"book":"Starter English","lesson":1,"words":[{"ja":"apple","kana":"ˈæp.əl","zh":"蘋果"}],"examples":[{"ja":"I eat an apple.","zh":"我吃一顆蘋果。"}],"verb_forms":["past"]}`

	if _, err := ParseCourse(strings.NewReader(file)); !errors.Is(err, ErrCourseInvalid) {
		t.Errorf("ParseCourse error = %v, want the unknown Japanese verb form rejected", err)
	}
	c, err := ParseCourseFor(strings.NewReader(file), nil)
	if err != nil {
		t.Fatalf("ParseCourseFor without rules: %v", err)
	}
	if c.Book != "Starter English" || c.Lessons[0].Words[0].JA != "apple" || c.Lessons[0].Examples[0].JA != "I eat an apple." {
		t.Errorf("course = %+v, want the English lesson kept", c)
	}

	missing := `{"book":"Starter English","lesson":1,"words":[{"zh":"蘋果"}]}`
	if _, err := ParseCourseFor(strings.NewReader(missing), nil); !errors.Is(err, ErrCourseInvalid) {
		t.Errorf("ParseCourseFor error = %v, want a word with no text rejected for every language", err)
	}
}

func TestParseCourseForRunsRulesInLessonOrder(t *testing.T) {
	var seen []int
	rules := func(l *CourseFileLesson) error {
		seen = append(seen, l.Lesson)
		if l.Title != strings.TrimSpace(l.Title) {
			t.Errorf("lesson %d title %q reached the rules untrimmed", l.Lesson, l.Title)
		}
		return nil
	}
	file := `{"book":"Starter English","lessons":[{"lesson":1,"title":" One ","words":[{"ja":"cat"}]},{"lesson":2,"words":[{"ja":"dog"}]}]}`
	if _, err := ParseCourseFor(strings.NewReader(file), rules); err != nil {
		t.Fatalf("ParseCourseFor: %v", err)
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Errorf("rules saw lessons %v, want [1 2]", seen)
	}
}
