package course

import (
	"slices"
	"testing"
)

func TestCourseSentences(t *testing.T) {
	c := Course{ID: 7, Lessons: []Lesson{
		{Number: 1, Examples: []Example{{Target: "私は学生です。", Meaning: "我是學生。"}, {Target: "はい。", Meaning: ""}, {Target: " 私は学生です。 ", Meaning: "重複"}}},
		{Number: 2, Examples: []Example{{Target: "これは本です。", Meaning: "這是書。"}}},
		{Number: 3, Examples: []Example{{Target: "あれは雑誌です。", Meaning: "那是雜誌。"}}},
	}}
	got := c.Sentences(2, false)
	want := []Sentence{
		{Target: "私は学生です。", Meaning: "我是學生。", Course: 7, Lesson: 1},
		{Target: "これは本です。", Meaning: "這是書。", Course: 7, Lesson: 2},
	}
	if !slices.Equal(got, want) {
		t.Errorf("Sentences(2) = %v, want %v", got, want)
	}
	if got := c.Sentences(3, true); len(got) != 1 || got[0].ItemKey() != "あれは雑誌です。" {
		t.Errorf("Sentences(3, only) = %v, want lesson 3's sentence", got)
	}
}
