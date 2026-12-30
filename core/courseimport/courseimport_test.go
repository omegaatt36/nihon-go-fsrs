package courseimport

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

type memStore struct {
	courses map[string]course.Course
	current map[string]int
	saves   []bool
}

func (m *memStore) SaveCourse(_ context.Context, _ int64, c course.Course, replace bool) (int64, error) {
	m.saves = append(m.saves, replace)
	old, ok := m.courses[c.Title]
	if !ok {
		m.current[c.Title] = c.CurrentLesson
	}
	if ok && !replace {
		byNumber := map[int]course.Lesson{}
		for _, l := range old.Lessons {
			byNumber[l.Number] = l
		}
		for _, l := range c.Lessons {
			byNumber[l.Number] = l
		}
		c.Lessons = nil
		for n := 1; n <= 9999; n++ {
			if l, ok := byNumber[n]; ok {
				c.Lessons = append(c.Lessons, l)
			}
		}
	}
	m.courses[c.Title] = c
	return 1, nil
}

func (m *memStore) Courses(context.Context, int64) ([]course.Summary, error) { return nil, nil }

func (m *memStore) Course(context.Context, int64, int64) (course.Course, bool, error) {
	return course.Course{}, false, nil
}

func (m *memStore) SetCurrentLesson(context.Context, int64, int64, int) (bool, error) {
	return false, nil
}
func (m *memStore) DeleteCourse(context.Context, int64, int64) (bool, error) { return false, nil }

func TestImport(t *testing.T) {
	fsys := fstest.MapFS{
		"sample/course.json": {Data: []byte(`{"book":"Harbor","lessons":[
			{"lesson":1,"title":"One","words":[{"ja":"ship","kana":"ʃɪp","zh":"船"}]},
			{"lesson":2,"title":"Two","words":[{"ja":"dock","kana":"dɑːk","zh":"碼頭"}]}]}`)},
		"sample/lesson02.json": {Data: []byte(`{"book":"Harbor","lesson":2,"title":"Two","words":[
			{"ja":"ships","kana":"ʃɪps","zh":"船"},{"ja":"crane","kana":"kreɪn","zh":"起重機"}]}`)},
		"sample/lesson03.csv": {Data: []byte("book,lesson,title,ja,kana,zh\nHarbor,3,Three,anchor,,錨\n")},
		"sample/refused.json": {Data: []byte(`{"book":"Harbor","lesson":4,"title":"refused","words":[{"ja":"mast","kana":"mæst","zh":"桅杆"}]}`)},
		"sample/broken.json":  {Data: []byte(`{"book":`)},
		"sample/notes.txt":    {Data: []byte("not a course")},
		"README.md":           {Data: []byte("not a course")},
	}
	store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
	res, err := harborImporter(store).files(t.Context(), 7, fsys)
	if err != nil {
		t.Fatalf("files: %v", err)
	}
	if res.Files != 3 || res.Lessons != 4 || res.Words != 5 || res.Matched != 2 || res.Own != 2 || len(res.Failed) != 2 {
		t.Errorf("result = %+v, want 3 files, 4 lessons, 5 words with 2 matched and 2 own, and 2 files failed", res)
	}
	c := store.courses["Harbor"]
	if len(c.Lessons) != 3 || c.Lessons[2].Entries[0].Word != "anchor" {
		t.Errorf("course = %+v, want lesson 3 from the table", c)
	}
	if len(c.Lessons[1].Entries) != 2 || c.Lessons[1].Entries[0].ItemKey != "ship" {
		t.Errorf("course = %+v, want lesson 2 from its own file with ships matched", c)
	}
	if want := []bool{true, false, false}; !slices.Equal(store.saves, want) {
		t.Errorf("saves = %v, want the whole book replaced, then lessons 2 and 3 merged", store.saves)
	}
}

func harborImporter(store course.Store) Importer {
	return Importer{
		Store: store,
		Rules: func(l *course.FileLesson) error {
			if l.Title == "refused" {
				return errors.New("the app refuses this lesson")
			}
			return nil
		},
		Build: func(in course.Import) course.Course {
			return course.Build(in, func(w course.FileWord) string {
				if strings.TrimSuffix(w.Target, "s") == "ship" {
					return "ship"
				}
				return ""
			})
		},
		Key: func(e course.Entry) string {
			if e.Word == "crane" {
				return ""
			}
			return e.Word
		},
	}
}

func TestDirMissing(t *testing.T) {
	store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
	if _, err := harborImporter(store).Dir(t.Context(), 7, t.TempDir()+"/missing"); err == nil {
		t.Error("Dir on a missing dir: want an error")
	}
}

func TestAtStartup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/lesson.json", []byte(`{"book":"Harbor","lesson":1,"title":"One","words":[{"ja":"ship","kana":"ʃɪp","zh":"船"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name   string
		userID int64
		dir    string
		want   int
	}{
		{"imports", 0, dir, 1},
		{"no dir", 7, " ", 0},
		{"no account", -1, dir, 0},
		{"missing dir", 7, dir + "/missing", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
			harborImporter(store).AtStartup(t.Context(), tt.userID, tt.dir)
			if len(store.saves) != tt.want {
				t.Errorf("saves = %v, want %d", store.saves, tt.want)
			}
		})
	}
}
