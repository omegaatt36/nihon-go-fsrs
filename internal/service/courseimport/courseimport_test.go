package courseimport

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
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

func TestImportFS(t *testing.T) {
	fsys := fstest.MapFS{
		"sample/course.json": {Data: []byte(`{"book":"課本","lessons":[
			{"lesson":1,"title":"第一課","words":[{"ja":"私","kana":"わたし","zh":"我","pos":"代名詞"}]},
			{"lesson":2,"title":"第二課","words":[{"ja":"学生","kana":"がくせい","zh":"學生","pos":"名詞"}]}]}`)},
		"sample/lesson02.json": {Data: []byte(`{"book":"課本","lesson":2,"title":"第二課","words":[
			{"ja":"教えます","kana":"おしえます","zh":"教","pos":"動詞II"},{"ja":"田中","kana":"たなか","zh":"人名","pos":"名詞"}]}`)},
		"sample/lesson03.csv": {Data: []byte("book,lesson,title,ja,kana,zh\n課本,3,第三課,ぬえぽ,,測試\n")},
		"sample/broken.json":  {Data: []byte(`{"book":`)},
		"sample/notes.txt":    {Data: []byte("not a course")},
		"README.md":           {Data: []byte("not a course")},
	}
	store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
	res, err := importFS(context.Background(), store, testutil.Catalog(), 7, fsys, jpcourse.LessonRules)
	if err != nil {
		t.Fatalf("importFS: %v", err)
	}
	if res.Files != 3 || res.Lessons != 4 || res.Words != 5 || res.Matched != 3 || res.Own != 2 || len(res.Failed) != 1 {
		t.Errorf("result = %+v, want 3 files, 4 lessons, 5 words with 3 matched, 2 own and broken.json failed", res)
	}
	c := store.courses["課本"]
	if len(c.Lessons) != 3 || domain.CourseEntryKey(c.Lessons[2].Entries[0]) != "ぬえぽ\tぬえぽ" {
		t.Errorf("course = %+v, want lesson 3 from the table as an own word", c)
	}
	if len(c.Lessons[1].Entries) != 2 || c.Lessons[1].Entries[0].ItemKey != "教える\tおしえる" {
		t.Errorf("course = %+v, want lesson 2 from its own file with 教えます matched", c)
	}
	if len(store.saves) != 3 || !store.saves[0] || store.saves[1] || store.saves[2] {
		t.Errorf("saves = %v, want the whole book replaced, then lessons 2 and 3 merged", store.saves)
	}
}

func TestImportDirMissing(t *testing.T) {
	store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
	if _, err := ImportDir(context.Background(), store, testutil.Catalog(), 7, t.TempDir()+"/missing"); err == nil {
		t.Error("ImportDir on a missing dir: want an error")
	}
}
