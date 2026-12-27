package editor

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

func TestScanCourseDirSubdirsPairing(t *testing.T) {
	root := t.TempDir()
	coursesDir := filepath.Join(root, "courses")
	grammarDir := filepath.Join(root, "grammar")
	if err := os.MkdirAll(coursesDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(grammarDir, 0o755); err != nil {
		t.Fatal(err)
	}

	b1 := course.File{Book: "Demo Notes 1", Lessons: []course.FileLesson{{Lesson: 1, Title: "L1"}}}
	g1 := course.GrammarBookFile{Book: "DemoNotes1", Points: []course.GrammarPointDef{{Key: "g1", Lesson: 1, Blanks: []string{"(a)"}, Options: []string{"a", "b", "c", "d"}}}}
	if err := SaveCourseFile(filepath.Join(coursesDir, "alpha.json"), b1); err != nil {
		t.Fatal(err)
	}
	if err := SaveGrammarFile(filepath.Join(grammarDir, "rules-one.json"), g1); err != nil {
		t.Fatal(err)
	}

	b2 := course.File{Book: "Stem Match Book", Lessons: []course.FileLesson{{Lesson: 1, Title: "L1"}}}
	g2 := course.GrammarBookFile{Book: "Different Title", Points: []course.GrammarPointDef{{Key: "g2", Lesson: 1, Blanks: []string{"(b)"}, Options: []string{"a", "b", "c", "d"}}}}
	if err := SaveCourseFile(filepath.Join(coursesDir, "beta.json"), b2); err != nil {
		t.Fatal(err)
	}
	if err := SaveGrammarFile(filepath.Join(grammarDir, "beta.json"), g2); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(coursesDir, "ignore.json"), []byte("{not valid"), 0o600); err != nil {
		t.Fatal(err)
	}

	slots, err := ScanCourseDir(root)
	if err == nil || !strings.Contains(err.Error(), "ignore.json") {
		t.Fatalf("missing broken file diagnostic: %v", err)
	}
	if len(slots) != 2 {
		t.Fatalf("got %d slots: %+v", len(slots), slots)
	}
	if filepath.Base(slots[0].CoursePath) != "alpha.json" || filepath.Base(slots[0].GrammarPath) != "rules-one.json" {
		t.Errorf("slot[0] = %+v, want alpha paired with rules-one by normalized title", slots[0])
	}
	if !strings.Contains(slots[0].Label, "(+grammar)") {
		t.Errorf("slot[0] label missing (+grammar): %q", slots[0].Label)
	}
	if filepath.Base(slots[1].CoursePath) != "beta.json" || filepath.Base(slots[1].GrammarPath) != "beta.json" {
		t.Errorf("slot[1] = %+v, want beta paired by filename stem", slots[1])
	}
}

func TestScanCourseDirFlatFallback(t *testing.T) {
	root := t.TempDir()
	b := course.File{Book: "Flat Book", Lessons: []course.FileLesson{{Lesson: 1, Title: "L1"}}}
	if err := SaveCourseFile(filepath.Join(root, "flat.json"), b); err != nil {
		t.Fatal(err)
	}
	slots, err := ScanCourseDir(root)
	if err != nil {
		t.Fatalf("ScanCourseDir flat: %v", err)
	}
	if len(slots) != 1 || slots[0].GrammarPath != "" || strings.Contains(slots[0].Label, "(+grammar)") {
		t.Fatalf("unexpected flat slots: %+v", slots)
	}
	if _, err := ScanCourseDir(t.TempDir()); err == nil {
		t.Error("expected error for empty directory")
	}
}
