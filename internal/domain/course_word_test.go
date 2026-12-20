package domain

import (
	"reflect"
	"testing"
)

func TestCourseWords(t *testing.T) {
	c := Course{ID: 3, Lessons: []CourseLesson{
		{Number: 1, Entries: []CourseEntry{{Word: " student ", Reading: "ˈstuː.dənt", Meaning: "學生"}, {Word: "pen"}, {Word: "student", Meaning: "學生"}}},
		{Number: 2, Entries: []CourseEntry{{Word: "station", Meaning: "車站"}}},
	}}
	tests := []struct {
		name    string
		through int
		only    bool
		want    []string
	}{
		{"up to a lesson", 2, false, []string{"student", "station"}},
		{"one lesson", 2, true, []string{"station"}},
		{"before a lesson", 1, false, []string{"student"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, w := range c.Words(tt.through, tt.only) {
				got = append(got, w.ItemKey())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("words = %v, want %v", got, tt.want)
			}
		})
	}
	if w := c.Words(1, true)[0]; w.Reading != "ˈstuː.dənt" || w.Course != 3 || w.Lesson != 1 {
		t.Errorf("word = %+v, want its reading, course and lesson", w)
	}
}
