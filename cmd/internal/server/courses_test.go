package server

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestImportCourses(t *testing.T) {
	c := &Config{DBPath: filepath.Join(t.TempDir(), "progress.db"), CoursesDir: "testdata"}
	store, err := c.OpenStore(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	c.ImportCourses(t.Context(), store, testutil.Catalog(), 0)
	c.ImportCourses(t.Context(), store, testutil.Catalog(), 7)
	if courses, err := store.Courses(t.Context(), 0); err != nil || len(courses) != 0 {
		t.Errorf("courses without an owner = %+v, %v, want none", courses, err)
	}
	courses, err := store.Courses(t.Context(), 7)
	if err != nil || len(courses) != 1 {
		t.Fatalf("courses = %+v, %v, want the sample", courses, err)
	}
	got, ok, err := store.Course(t.Context(), 7, courses[0].ID)
	if err != nil || !ok || len(got.Lessons) != 2 {
		t.Fatalf("course = %+v, %v, %v, want 2 lessons", got, ok, err)
	}
	var keys []string
	for _, l := range got.Lessons {
		for _, e := range l.Entries {
			keys = append(keys, domain.CourseEntryKey(e))
		}
	}
	want := []string{"私\tわたし", "学生\tがくせい", "ピアノ\tピアノ", "食べる\tたべる"}
	if !slices.Equal(keys, want) {
		t.Errorf("keys = %q, want %q", keys, want)
	}
}
