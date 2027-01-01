package drill

import (
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestGenerateLessonWord(t *testing.T) {
	word := func(text, meaning string, book int64, lesson int) course.Word {
		return course.Word{Text: text, Meaning: meaning, Course: book, Lesson: lesson}
	}
	answer := word("teacher", "老師", 1, 1)
	book := []course.Word{
		answer,
		word("Teacher", "教師", 1, 1),
		word("tutor", "老師", 1, 1),
		word("student", "學生", 1, 1),
		word("station", "車站", 1, 1),
		word("coffee", "咖啡", 1, 2),
		word("bread", "麵包", 2, 1),
	}
	q, ok := GenerateLessonWord(answer, book)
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
	if !CanAskLessonWord(answer, book) {
		t.Error("CanAskLessonWord = false for a word with a question")
	}
	if _, ok := GenerateLessonWord(answer, book[:4]); ok || CanAskLessonWord(answer, book[:4]) {
		t.Error("a question from fewer than three usable words")
	}
}

func TestGenerateLessonWordListening(t *testing.T) {
	word := func(text, meaning string) course.Word {
		return course.Word{Text: text, Meaning: meaning, Course: 1, Lesson: 1}
	}
	answer := word("teacher", "老師")
	book := []course.Word{answer, word("tutor", "老師"), word("student", "學生"), word("pupil", "學生"), word("station", "車站"), word("coffee", "咖啡")}
	q, ok := GenerateLessonWordListening(answer, book)
	want := []string{"咖啡", "學生", "老師", "車站"}
	slices.Sort(want)
	if got := slices.Sorted(slices.Values(q.Options)); !ok || q.Prompt != "teacher" || q.Answer != "老師" || !slices.Equal(got, want) {
		t.Errorf("question = %+v, want the word to play and each meaning once", q)
	}
	if _, ok := GenerateLessonWordListening(answer, book[:5]); ok {
		t.Error("a question from fewer than three other meanings")
	}
}
