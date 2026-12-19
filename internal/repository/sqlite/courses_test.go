package sqlite

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func testCourse(title string, words ...string) domain.Course {
	c := domain.Course{Title: title, CurrentLesson: 1}
	for i, w := range words {
		c.Lessons = append(c.Lessons, domain.CourseLesson{
			Number: i + 1, Title: "第" + w, Entries: []domain.CourseEntry{
				{Word: w, Reading: "よみ", Meaning: "意思", POS: "名詞", ItemKey: w + "\tよみ"},
				{Word: "未收錄", Reading: "みしゅうろく"},
			}, Examples: []domain.CourseExample{{Target: w + "です。", Meaning: "是" + w + "。"}},
			Dialogue: []domain.CourseLine{{Speaker: "A", Target: w + "ですか。", Meaning: "是" + w + "嗎？"}, {Speaker: "B", Target: "はい、" + w + "です。"}},
		})
	}
	return c
}

func TestCourseRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	id, err := s.SaveCourse(ctx, 7, testCourse("課本", "一", "二"), true)
	if err != nil {
		t.Fatalf("SaveCourse: %v", err)
	}
	list, err := s.Courses(ctx, 7)
	if err != nil {
		t.Fatalf("Courses: %v", err)
	}
	want := domain.CourseSummary{ID: id, Title: "課本", CurrentLesson: 1, Lessons: 2, Entries: 4, Matched: 2}
	if len(list) != 1 || list[0] != want {
		t.Fatalf("Courses = %+v, want [%+v]", list, want)
	}

	c, ok, err := s.Course(ctx, 7, id)
	if err != nil || !ok {
		t.Fatalf("Course: ok=%v err=%v", ok, err)
	}
	if len(c.Lessons) != 2 || c.Lessons[1].Title != "第二" || c.Lessons[1].Entries[0].ItemKey != "二\tよみ" || c.Lessons[1].Entries[1].Word != "未收錄" {
		t.Errorf("Course = %+v, want both lessons with entries in order", c)
	}
	if c.Lessons[1].Entries[0].POS != "名詞" || len(c.Lessons[1].Examples) != 1 || c.Lessons[1].Examples[0].Target != "二です。" {
		t.Errorf("lesson 2 = %+v, want pos and the example", c.Lessons[1])
	}
	wantDialogue := []domain.CourseLine{{Speaker: "A", Target: "二ですか。", Meaning: "是二嗎？"}, {Speaker: "B", Target: "はい、二です。"}}
	if !slices.Equal(c.Lessons[1].Dialogue, wantDialogue) {
		t.Errorf("lesson 2 dialogue = %+v, want %+v", c.Lessons[1].Dialogue, wantDialogue)
	}

	if _, ok, _ := s.Course(ctx, 8, id); ok {
		t.Error("another user loaded the course")
	}
	if ok, _ := s.SetCurrentLesson(ctx, 8, id, 2); ok {
		t.Error("another user moved the current lesson")
	}
	if ok, _ := s.DeleteCourse(ctx, 8, id); ok {
		t.Error("another user deleted the course")
	}
}

func TestCourseReimportKeepsCurrentLesson(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	id, err := s.SaveCourse(ctx, 7, testCourse("課本", "一", "二"), true)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SetCurrentLesson(ctx, 7, id, 2); err != nil || !ok {
		t.Fatalf("SetCurrentLesson: ok=%v err=%v", ok, err)
	}
	again, err := s.SaveCourse(ctx, 7, testCourse("課本", "三"), true)
	if err != nil {
		t.Fatal(err)
	}
	if again != id {
		t.Errorf("reimport id = %d, want the same course %d", again, id)
	}
	c, _, _ := s.Course(ctx, 7, id)
	if c.CurrentLesson != 2 || len(c.Lessons) != 1 || c.Lessons[0].Entries[0].Word != "三" {
		t.Errorf("Course after reimport = %+v, want lesson 2 kept and the new content only", c)
	}
}

func TestCourseLessonImportReplacesOnlyThatLesson(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	id, err := s.SaveCourse(ctx, 7, testCourse("課本", "一", "二"), true)
	if err != nil {
		t.Fatal(err)
	}
	two := testCourse("課本", "x", "新")
	two.Lessons = two.Lessons[1:]
	if again, err := s.SaveCourse(ctx, 7, two, false); err != nil || again != id {
		t.Fatalf("SaveCourse lesson 2: id=%d err=%v, want the same course", again, err)
	}
	three := domain.Course{Title: "課本", CurrentLesson: 3, Lessons: []domain.CourseLesson{{Number: 3, Title: "第三"}}}
	if _, err := s.SaveCourse(ctx, 7, three, false); err != nil {
		t.Fatal(err)
	}
	c, _, _ := s.Course(ctx, 7, id)
	if c.CurrentLesson != 1 || len(c.Lessons) != 3 || c.Lessons[0].Entries[0].Word != "一" || c.Lessons[1].Entries[0].Word != "新" || len(c.Lessons[1].Examples) != 1 || c.Lessons[2].Title != "第三" ||
		len(c.Lessons[1].Dialogue) != 2 || c.Lessons[1].Dialogue[0].Target != "新ですか。" || len(c.Lessons[2].Dialogue) != 0 {
		t.Errorf("Course = %+v, want lesson 1 kept, lesson 2 replaced and lesson 3 added", c)
	}

	fresh, err := s.SaveCourse(ctx, 7, three, false)
	if err != nil || fresh != id {
		t.Fatalf("re-adding lesson 3: id=%d err=%v", fresh, err)
	}
	other := domain.Course{Title: "另一本", CurrentLesson: 5, Lessons: []domain.CourseLesson{{Number: 5}}}
	oid, err := s.SaveCourse(ctx, 7, other, false)
	if err != nil {
		t.Fatal(err)
	}
	if o, _, _ := s.Course(ctx, 7, oid); o.CurrentLesson != 5 {
		t.Errorf("new course from one lesson starts at %d, want 5", o.CurrentLesson)
	}
}

func TestDeleteCourse(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	id, err := s.SaveCourse(ctx, 7, testCourse("課本", "一"), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveLessonCheck(ctx, 7, domain.LessonCheck{CourseID: id, Lesson: 1, Correct: 9, Total: 10}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.DeleteCourse(ctx, 7, id); err != nil || !ok {
		t.Fatalf("DeleteCourse: ok=%v err=%v", ok, err)
	}
	if checks, _ := s.LessonChecks(ctx, 7, id); len(checks) != 0 {
		t.Errorf("lesson checks after delete = %+v, want none", checks)
	}
	if list, _ := s.Courses(ctx, 7); len(list) != 0 {
		t.Errorf("Courses after delete = %+v, want none", list)
	}
	var left int
	if err := s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM course_lessons) + (SELECT count(*) FROM course_entries) + (SELECT count(*) FROM course_examples) + (SELECT count(*) FROM course_dialogue)`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Errorf("%d lesson or entry rows left after delete", left)
	}
}

func TestCourseSeriesAndActiveVolume(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	first := testCourse("入門一", "一")
	first.Series, first.Volume = "入門", 1
	id1, err := s.SaveCourse(ctx, 7, first, true)
	if err != nil {
		t.Fatalf("SaveCourse: %v", err)
	}
	id2, err := s.SaveCourse(ctx, 7, testCourse("入門二", "二"), true)
	if err != nil {
		t.Fatalf("SaveCourse: %v", err)
	}

	// A lesson file that names no series keeps the stored one.
	if _, err := s.SaveCourse(ctx, 7, testCourse("入門一", "壱"), false); err != nil {
		t.Fatalf("SaveCourse lesson: %v", err)
	}
	c, _, err := s.Course(ctx, 7, id1)
	if err != nil || c.Series != "入門" || c.Volume != 1 || c.LessonSetOrder != 0 {
		t.Fatalf("course 1 = %q vol %d order %d (err %v), want 入門 vol 1 never set", c.Series, c.Volume, c.LessonSetOrder, err)
	}

	for _, id := range []int64{id2, id1} {
		if ok, err := s.SetCurrentLesson(ctx, 7, id, 1); err != nil || !ok {
			t.Fatalf("SetCurrentLesson(%d): ok=%v err=%v", id, ok, err)
		}
	}
	c1, _, _ := s.Course(ctx, 7, id1)
	c2, _, _ := s.Course(ctx, 7, id2)
	if c1.LessonSetOrder <= c2.LessonSetOrder {
		t.Errorf("lesson set order = %d and %d, want the course set last to be higher", c1.LessonSetOrder, c2.LessonSetOrder)
	}
}

func TestCourseLessonFormsRoundTrip(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	c := testCourse("課本", "一")
	c.Lessons[0].VerbForms = []domain.VerbForm{domain.FormMasu, domain.FormTe}
	c.Lessons[0].AdjForms = []domain.AdjForm{domain.AdjNegative}
	id, err := s.SaveCourse(ctx, 7, c, true)
	if err != nil {
		t.Fatalf("SaveCourse: %v", err)
	}
	got, _, err := s.Course(ctx, 7, id)
	if err != nil {
		t.Fatalf("Course: %v", err)
	}
	if l := got.Lessons[0]; len(l.VerbForms) != 2 || l.VerbForms[1] != domain.FormTe || len(l.AdjForms) != 1 || l.AdjForms[0] != domain.AdjNegative {
		t.Errorf("forms = %v and %v, want masu, te and negative", l.VerbForms, l.AdjForms)
	}
}
