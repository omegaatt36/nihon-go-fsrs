package course

import "testing"

func TestCourseCanDo(t *testing.T) {
	c := Course{Lessons: []Lesson{
		{Number: 1, Entries: []Entry{{Word: "ねこ", Reading: "ねこ"}, {Word: "いぬ", Reading: "いぬ"}, {Word: "猫", Reading: ""}}, Examples: []Example{
			{Target: "ねこです。", Meaning: "是貓。"}, {Target: "いぬです。", Meaning: "是狗。"}, {Target: "ねこです。", Meaning: "是貓。"}, {Target: "とりです。"},
		}},
		{Number: 2, Entries: []Entry{{Word: "とり", Reading: "とり"}}},
		{Number: 3},
	}}
	spokenKey := func(e Entry) string {
		if e.Reading == "" {
			return ""
		}
		return e.Word + "\t" + e.Reading
	}
	set := func(keys ...string) func(string) bool {
		m := map[string]bool{}
		for _, k := range keys {
			m[k] = true
		}
		return func(key string) bool { return m[key] }
	}
	tests := []struct {
		name      string
		lesson    int
		words     func(string) bool
		sentences func(string) bool
		want      LessonCanDo
	}{
		{"counts drillable words and translated sentences once", 1, set("ねこ\tねこ"), set("いぬです。"), LessonCanDo{Sentences: 2, Understood: 1, Words: 2, Known: 1}},
		{"is done when everything is in hand", 1, set("ねこ\tねこ", "いぬ\tいぬ"), set("ねこです。", "いぬです。"), LessonCanDo{Sentences: 2, Understood: 2, Words: 2, Known: 2, Done: true}},
		{"needs only the words when a lesson has no sentences", 2, set("とり\tとり"), set(), LessonCanDo{Words: 1, Known: 1, Done: true}},
		{"is never done with nothing to drill", 3, set(), set(), LessonCanDo{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.CanDo(tt.lesson, spokenKey, tt.words, tt.sentences)
			if got != tt.want {
				t.Errorf("CanDo = %+v, want %+v", got, tt.want)
			}
		})
	}
}
