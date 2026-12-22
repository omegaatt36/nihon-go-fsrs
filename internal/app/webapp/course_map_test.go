package webapp

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestCoursesPageMapsEachLesson(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	importTestCourse(t, h)
	for _, key := range []string{"私\tわたし", "本\tほん", "雑誌\tざっし", "辞書\tじしょ", "新聞\tしんぶん"} {
		if err := store.Mark(t.Context(), vocabMarksTestUserID, key, domain.MarkKnown); err != nil {
			t.Fatalf("Mark(%q): %v", key, err)
		}
	}

	list := decodeEnvelope[coursesView](t, serve(t, h.handleCourses, "/ui/api/courses", nil)).Data
	if len(list.Courses) != 1 {
		t.Fatalf("courses = %+v, want the imported course", list.Courses)
	}
	c := list.Courses[0]
	type cell struct {
		number  int
		state   string
		current bool
	}
	var got []cell
	for _, l := range c.Map {
		got = append(got, cell{l.Number, l.State, l.Current})
	}
	want := []cell{{1, lessonStarted, true}, {2, lessonDone, false}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("map = %+v, want lesson 1 started and current, lesson 2 done", got)
	}
	if c.Done != 1 || c.Map[1].Known != c.Map[1].Words || c.Map[0].Known != 1 {
		t.Errorf("course = %+v, want one lesson done with its words known", c)
	}
}
