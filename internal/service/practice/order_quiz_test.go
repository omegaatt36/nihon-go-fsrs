package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func TestGenerateOrderNeverKeepsTheSentenceOrder(t *testing.T) {
	o := jpcourse.CourseOrder{
		Sentence: course.Sentence{Target: "私はバスで学校へ行きます。", Meaning: "我搭公車去學校。", Lesson: 5},
		Chunks:   []string{"私は", "バスで", "学校へ", "行きます。"},
	}
	for range 200 {
		q, ok := GenerateOrder(o)
		if !ok {
			t.Fatal("GenerateOrder failed")
		}
		if slices.Equal(q.Chunks, o.Chunks) {
			t.Fatalf("chunks came back in order: %q", q.Chunks)
		}
		sorted, want := slices.Clone(q.Chunks), slices.Clone(o.Chunks)
		slices.Sort(sorted)
		slices.Sort(want)
		if !slices.Equal(sorted, want) {
			t.Fatalf("chunks %q are not the sentence's %q", q.Chunks, o.Chunks)
		}
	}
	if _, ok := GenerateOrder(jpcourse.CourseOrder{Chunks: []string{"はい。"}}); ok {
		t.Error("a single chunk cannot be shuffled")
	}
}
