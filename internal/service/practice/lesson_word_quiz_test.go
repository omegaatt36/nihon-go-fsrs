package practice

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestGenerateLessonWord(t *testing.T) {
	word := func(text, meaning string, course int64, lesson int) domain.CourseWord {
		return domain.CourseWord{Text: text, Meaning: meaning, Course: course, Lesson: lesson}
	}
	answer := word("teacher", "老師", 1, 1)
	course := []domain.CourseWord{
		answer,
		word("Teacher", "教師", 1, 1),
		word("tutor", "老師", 1, 1),
		word("student", "學生", 1, 1),
		word("station", "車站", 1, 1),
		word("coffee", "咖啡", 1, 2),
		word("bread", "麵包", 2, 1),
	}
	q, ok := GenerateLessonWord(answer, course)
	if !ok {
		t.Fatal("no question from four other words")
	}
	if q.Prompt != "老師" || q.Answer != "teacher" || len(q.Options) != 4 || !slices.Contains(q.Options, "teacher") {
		t.Fatalf("question = %+v, want the meaning and four options with the answer", q)
	}
	for _, unsafe := range []string{"Teacher", "tutor", "bread"} {
		if slices.Contains(q.Options, unsafe) {
			t.Errorf("options %v hold %q: the same word, the same meaning or another course", q.Options, unsafe)
		}
	}
	if !slices.Contains(q.Options, "coffee") {
		t.Errorf("options %v lack the later lesson's word, the only one left to fill them", q.Options)
	}
	if _, ok := GenerateLessonWord(answer, course[:4]); ok {
		t.Error("a question from fewer than three usable words")
	}
}
