package courseimport

import (
	"context"
	"testing"
	"testing/fstest"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

type memStore struct {
	courses map[string]domain.Course
	current map[string]int
	saves   []bool
}

func (m *memStore) SaveCourse(_ context.Context, _ int64, c domain.Course, replace bool) (int64, error) {
	m.saves = append(m.saves, replace)
	old, ok := m.courses[c.Title]
	if !ok {
		m.current[c.Title] = c.CurrentLesson
	}
	if ok && !replace {
		byNumber := map[int]domain.CourseLesson{}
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

func (m *memStore) Courses(context.Context, int64) ([]domain.CourseSummary, error) { return nil, nil }

func (m *memStore) Course(context.Context, int64, int64) (domain.Course, bool, error) {
	return domain.Course{}, false, nil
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
		"sample/broken.json": {Data: []byte(`{"book":`)},
		"README.md":          {Data: []byte("not a course")},
	}
	store := &memStore{courses: map[string]domain.Course{}, current: map[string]int{}}
	res, err := importFS(context.Background(), store, testutil.Catalog(), 7, fsys)
	if err != nil {
		t.Fatalf("importFS: %v", err)
	}
	if res.Files != 2 || res.Lessons != 3 || res.Words != 4 || res.Matched != 3 || len(res.Failed) != 1 {
		t.Errorf("result = %+v, want 2 files, 3 lessons, 4 words with 3 matched and broken.json failed", res)
	}
	c := store.courses["課本"]
	if len(c.Lessons) != 2 || len(c.Lessons[1].Entries) != 2 || c.Lessons[1].Entries[0].ItemKey != "教える\tおしえる" {
		t.Errorf("course = %+v, want lesson 2 from its own file with 教えます matched", c)
	}
	if len(store.saves) != 2 || !store.saves[0] || store.saves[1] {
		t.Errorf("saves = %v, want the whole book replaced and then lesson 2 merged", store.saves)
	}
}

func TestImportDirMissing(t *testing.T) {
	store := &memStore{courses: map[string]domain.Course{}, current: map[string]int{}}
	if _, err := ImportDir(context.Background(), store, testutil.Catalog(), 7, t.TempDir()+"/missing"); err == nil {
		t.Error("ImportDir on a missing dir: want an error")
	}
}
