package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestSeriesOfReadsTheTitle(t *testing.T) {
	for _, tc := range []struct {
		title  string
		name   string
		volume int
	}{
		{"Primer 2", "Primer", 2},
		{"入門日語 第3冊", "入門日語", 3},
		{"入門日語３", "入門日語", 3},
		{"入門日語 第 4 巻", "入門日語", 4},
		{"Primer Vol. 1", "Primer", 1},
		{"Primer (2)", "Primer (2)", 0},
		{"Notes 2026", "Notes 2026", 0},
		{"Primer 0", "Primer 0", 0},
		{"12", "12", 0},
		{"Primer", "Primer", 0},
	} {
		name, volume := SeriesOf(Course{Title: tc.title})
		if name != tc.name || volume != tc.volume {
			t.Errorf("SeriesOf(%q) = %q, %d; want %q, %d", tc.title, name, volume, tc.name, tc.volume)
		}
	}
}

func TestSeriesOfPrefersTheCourseFile(t *testing.T) {
	name, volume := SeriesOf(Course{Title: "Workbook A", Series: "Primer", Volume: 3})
	if name != "Primer" || volume != 3 {
		t.Errorf("SeriesOf = %q, %d; want Primer, 3", name, volume)
	}
	name, volume = SeriesOf(Course{Title: "Primer 2", Series: "Course"})
	if name != "Course" || volume != 2 {
		t.Errorf("SeriesOf = %q, %d; want the file's series with the title's volume", name, volume)
	}
}

func seriesCourse(id int64, title string, lessons ...int) Course {
	c := Course{ID: id, Title: title, CurrentLesson: lessons[0]}
	for _, n := range lessons {
		c.Lessons = append(c.Lessons, CourseLesson{Number: n, Entries: []CourseEntry{{Word: title, ItemKey: title + "\t" + string(rune('a'+n))}}})
	}
	return c
}

func TestGroupSeriesJoinsVolumesInOrder(t *testing.T) {
	courses := []Course{
		seriesCourse(1, "Primer 2", 5, 6),
		seriesCourse(2, "Reader", 1),
		seriesCourse(3, "Primer 1", 1, 2),
		{ID: 4, Title: "Primer 3"},
	}
	got := GroupSeries(courses)
	if len(got) != 2 || got[0].Name != "Primer" || got[1].Name != "Reader" {
		t.Fatalf("series = %+v, want Primer then Reader", got)
	}
	vols := got[0].Volumes
	if len(vols) != 2 || vols[0].ID != 3 || vols[1].ID != 1 {
		t.Fatalf("Primer volumes = %+v, want 1 then 2, the empty volume left out", vols)
	}
	if got[0].Active != 0 {
		t.Errorf("Active = %d, want the first volume before any lesson is set", got[0].Active)
	}
	if n := len(got[0].AllKeys()); n != 4 {
		t.Errorf("AllKeys = %d keys, want 4", n)
	}
}

func TestSeriesFollowsTheLessonSetLast(t *testing.T) {
	one, two := seriesCourse(1, "Primer 1", 1, 2), seriesCourse(2, "Primer 2", 1, 2)
	one.LessonSetOrder, two.LessonSetOrder = 2, 1
	s := GroupSeries([]Course{one, two})[0]
	if s.Current().ID != 1 {
		t.Fatalf("current = %d, want volume 1, set last", s.Current().ID)
	}
	c, l, ok := s.Next()
	if !ok || c.ID != 1 || l.Number != 2 {
		t.Errorf("Next = %d lesson %d (%v), want lesson 2 of volume 1", c.ID, l.Number, ok)
	}

	s.Volumes[0].CurrentLesson = 2
	c, l, ok = s.Next()
	if !ok || c.ID != 2 || l.Number != 1 {
		t.Errorf("Next = %d lesson %d (%v), want volume 2's first lesson after the last", c.ID, l.Number, ok)
	}

	s.Active = 1
	s.Volumes[1].CurrentLesson = 2
	if _, _, ok := s.Next(); ok {
		t.Error("Next found a lesson after the series' last")
	}
}

func TestParseCourseSeriesFields(t *testing.T) {
	in, err := ParseCourse(strings.NewReader(`{"book":"Workbook","series":"Primer","volume":2,"lessons":[{"lesson":1,"title":"One","words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	if in.Series != "Primer" || in.Volume != 2 {
		t.Errorf("series = %q volume %d, want Primer 2", in.Series, in.Volume)
	}

	in, err = ParseCourse(strings.NewReader(`[{"book":"Workbook","series":"Primer","volume":2,"lesson":1,"title":"One","words":[{"ja":"本","kana":"ほん","zh":"書"}]},{"book":"Workbook","series":"Primer","volume":2,"lesson":2,"title":"Two","words":[{"ja":"山","kana":"やま","zh":"山"}]}]`))
	if err != nil || in.Series != "Primer" || in.Volume != 2 || in.Lessons[1].Series != "" {
		t.Errorf("lesson array = %+v (err %v), want the shared series lifted off the lessons", in, err)
	}

	for name, file := range map[string]string{
		"mismatched lessons":  `[{"book":"W","volume":1,"lesson":1,"title":"A","words":[{"ja":"本","kana":"ほん","zh":"書"}]},{"book":"W","volume":2,"lesson":2,"title":"B","words":[{"ja":"山","kana":"やま","zh":"山"}]}]`,
		"series in a lesson":  `{"book":"W","lessons":[{"series":"P","lesson":1,"title":"A","words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`,
		"negative volume":     `{"book":"W","volume":-1,"lesson":1,"title":"A","words":[{"ja":"本","kana":"ほん","zh":"書"}]}`,
		"volume out of range": `{"book":"W","volume":1000,"lesson":1,"title":"A","words":[{"ja":"本","kana":"ほん","zh":"書"}]}`,
	} {
		if _, err := ParseCourse(strings.NewReader(file)); err == nil {
			t.Errorf("%s: ParseCourse accepted it", name)
		}
	}
}

func TestFirstUnmetSearchesEarlierVolumesFirst(t *testing.T) {
	one, two := seriesCourse(1, "Primer 1", 1, 2), seriesCourse(2, "Primer 2", 3, 4)
	two.LessonSetOrder, two.CurrentLesson = 1, 3
	s := GroupSeries([]Course{one, two})[0]
	met := map[string]bool{}
	for _, l := range one.Lessons {
		met[l.Entries[0].ItemKey] = true
	}

	c, l, unmet, ok := s.FirstUnmet(func(key string) bool { return met[key] })
	if !ok || c.ID != 2 || l.Number != 3 || unmet != 1 {
		t.Errorf("FirstUnmet = %d lesson %d, %d unmet (%v); want volume 2 lesson 3", c.ID, l.Number, unmet, ok)
	}

	delete(met, one.Lessons[1].Entries[0].ItemKey)
	if c, l, _, _ := s.FirstUnmet(func(key string) bool { return met[key] }); c.ID != 1 || l.Number != 2 {
		t.Errorf("FirstUnmet = %d lesson %d, want volume 1 lesson 2 before the current volume", c.ID, l.Number)
	}

	met[one.Lessons[1].Entries[0].ItemKey] = true
	met[two.Lessons[0].Entries[0].ItemKey] = true
	if _, _, _, ok := s.FirstUnmet(func(key string) bool { return met[key] }); ok {
		t.Error("FirstUnmet looked past the reached lesson")
	}
}

func TestParseCourseLessonForms(t *testing.T) {
	in, err := ParseCourse(strings.NewReader(`{"book":"W","lessons":[{"lesson":1,"title":"A","verb_forms":[" te ","nai"],"adjective_forms":["past"],"words":[{"ja":"本","kana":"ほん","zh":"書"}]}]}`))
	if err != nil {
		t.Fatalf("ParseCourse: %v", err)
	}
	c := (*VocabIndex)(nil).BuildCourse(in)
	if l := c.Lessons[0]; len(l.VerbForms) != 2 || l.VerbForms[0] != FormTe || l.VerbForms[1] != FormNai || len(l.AdjForms) != 1 || l.AdjForms[0] != AdjPast {
		t.Errorf("lesson forms = %v and %v, want te, nai and past", l.VerbForms, l.AdjForms)
	}
	table, err := ParseCourse(strings.NewReader("book,lesson,ja,kana,zh,verb_forms\nW,1,本,ほん,書,masu te\nW,1,山,やま,山,\n"))
	if err != nil || len(table.Lessons[0].VerbForms) != 2 {
		t.Errorf("table forms = %+v (err %v), want masu and te from the first row", table.Lessons, err)
	}
	var fieldErr *CourseFieldError
	if _, err := ParseCourse(strings.NewReader(`{"book":"W","lesson":1,"title":"A","verb_forms":["teh"],"words":[]}`)); !errors.As(err, &fieldErr) || fieldErr.Field != "verb_forms" {
		t.Errorf("unknown form: err = %v, want a verb_forms field error", err)
	}
}

func TestReachedLessonsStopAtTheCurrentLesson(t *testing.T) {
	one, two := seriesCourse(1, "Primer 1", 1, 2), seriesCourse(2, "Primer 2", 3, 4)
	two.LessonSetOrder, two.CurrentLesson = 1, 3
	var got []int
	var volumes []int64
	for _, r := range GroupSeries([]Course{one, two})[0].ReachedLessons() {
		got = append(got, r.Lesson.Number)
		volumes = append(volumes, r.Course.ID)
	}
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Errorf("reached = %v, want 1, 2 and 3", got)
	}
	if len(volumes) != 3 || volumes[1] != 1 || volumes[2] != 2 {
		t.Errorf("volumes = %v, want 1, 1 and 2", volumes)
	}
}
