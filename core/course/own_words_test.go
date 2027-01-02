package course_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
)

func TestOwnWords(t *testing.T) {
	const userID = 7
	ctx := t.Context()
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	own := course.OwnWords{Store: store}
	texts := func(userID int64) (out []string) {
		words, err := own.Words(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range words {
			if w.Lesson != 0 {
				t.Errorf("%s belongs to lesson %d", w.Text, w.Lesson)
			}
			out = append(out, w.Text+"="+w.Meaning)
		}
		return out
	}
	textbooks := func() int {
		list, err := course.Textbooks(store).Courses(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}

	if err := own.Remove(ctx, userID, "data"); err != nil || len(texts(userID)) != 0 {
		t.Fatalf("removing from an empty list: %v", err)
	}
	if all, err := store.Courses(ctx, userID); err != nil || len(all) != 0 {
		t.Fatalf("courses = %+v, %v; want none before the first word", all, err)
	}
	for _, e := range []course.Entry{{Word: "data", Meaning: "資料"}, {Word: "Tuesday", Meaning: "星期二"}, {Word: "data", Meaning: "數據"}, {Word: "tuesday", Meaning: "週二"}} {
		if err := own.Save(ctx, userID, e); err != nil {
			t.Fatal(err)
		}
	}
	if got := fmt.Sprint(texts(userID)); got != "[data=數據 tuesday=週二]" {
		t.Errorf("words = %s, want each once with its last meaning", got)
	}
	if got := texts(8); len(got) != 0 {
		t.Errorf("another learner has %v", got)
	}
	if n := textbooks(); n != 0 {
		t.Errorf("%d textbooks, want the own words left out", n)
	}
	if _, err := course.Textbooks(store).SaveCourse(ctx, userID, course.Course{Title: course.OwnWordsTitle}, true); !errors.Is(err, course.ErrInvalid) {
		t.Errorf("a textbook took the title of the own words: %v", err)
	}
	if _, err := course.Textbooks(store).SaveCourse(ctx, userID, course.Course{Title: "Book", CurrentLesson: 1, Lessons: []course.Lesson{{Number: 1}}}, true); err != nil || textbooks() != 1 {
		t.Errorf("saving a textbook: %v, %d textbooks", err, textbooks())
	}
	if err := own.Remove(ctx, userID, "data"); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(texts(userID)); got != "[tuesday=週二]" {
		t.Errorf("after removing, words = %s", got)
	}

	full := course.Lesson{Number: 1}
	for i := range course.MaxOwnWords {
		full.Entries = append(full.Entries, course.Entry{Word: fmt.Sprintf("word %d", i), Meaning: "字"})
	}
	if _, err := store.SaveCourse(ctx, userID, course.Course{Title: course.OwnWordsTitle, CurrentLesson: 1, Lessons: []course.Lesson{full}}, true); err != nil {
		t.Fatal(err)
	}
	if err := own.Save(ctx, userID, course.Entry{Word: "more", Meaning: "更多"}); !errors.Is(err, course.ErrOwnWordsFull) {
		t.Errorf("saving past the limit: %v", err)
	}
	if err := own.Save(ctx, userID, course.Entry{Word: "word 0", Meaning: "改過"}); err != nil {
		t.Errorf("changing a word of a full list: %v", err)
	}
}
