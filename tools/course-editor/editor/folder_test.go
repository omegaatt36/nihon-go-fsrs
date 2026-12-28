package editor

import (
	"maps"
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

func writeBooks(t *testing.T, root string, courses, grammars map[string]string) {
	t.Helper()
	for name, title := range courses {
		b := course.File{Book: title, Lessons: []course.FileLesson{{Lesson: 1, Title: "L1"}}}
		if err := SaveCourseFile(filepath.Join(root, "courses", name), b); err != nil {
			t.Fatal(err)
		}
	}
	for name, title := range grammars {
		g := course.GrammarBookFile{Book: title, Points: []course.GrammarPointDef{{
			Key: name, Lesson: 1, Blanks: []string{"(a)"}, Options: []string{"a", "b", "c", "d"},
		}}}
		if err := SaveGrammarFile(filepath.Join(root, "grammar", name), g); err != nil {
			t.Fatal(err)
		}
	}
}

func TestScanPairsGrammar(t *testing.T) {
	for name, tc := range map[string]struct {
		courses, grammars, want map[string]string
		issue                   string
	}{
		"a title match wins over another book's file name": {
			courses:  map[string]string{"a.json": "X", "b.json": "Y"},
			grammars: map[string]string{"a.json": "Y"},
			want:     map[string]string{"a.json": "", "b.json": "a.json"},
		},
		"books with one title share its grammar": {
			courses:  map[string]string{"a.json": "X", "b.json": "X"},
			grammars: map[string]string{"x.json": "X"},
			want:     map[string]string{"a.json": "x.json", "b.json": "x.json"},
		},
		"a second grammar file for one title is reported": {
			courses:  map[string]string{"a.json": "X", "b.json": "Y"},
			grammars: map[string]string{"b.json": "X", "a.json": "X"},
			want:     map[string]string{"a.json": "a.json", "b.json": ""},
			issue:    "b.json: book \"X\" already has its grammar in a.json",
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeBooks(t, root, tc.courses, tc.grammars)
			slots, err := ScanCourseDir(root)
			if (tc.issue == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.issue)) {
				t.Errorf("error = %v, want one with %q", err, tc.issue)
			}
			got := map[string]string{}
			for _, s := range slots {
				got[filepath.Base(s.CoursePath)] = strings.TrimPrefix(s.GrammarPath, filepath.Join(root, "grammar")+string(filepath.Separator))
			}
			if !maps.Equal(got, tc.want) {
				t.Errorf("pairs = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSuggestGrammarFile(t *testing.T) {
	root := t.TempDir()
	coursePath := filepath.Join(root, "courses", "Book1.csv")
	if dir, name := SuggestGrammarFile(root, coursePath); dir != "" || name != "grammar.json" {
		t.Errorf("without a grammar folder = %q, %q", dir, name)
	}
	want := filepath.Join(root, "grammar")
	if err := os.Mkdir(want, 0o755); err != nil {
		t.Fatal(err)
	}
	if dir, name := SuggestGrammarFile(root, coursePath); dir != want || name != "book1.json" {
		t.Errorf("with a grammar folder = %q, %q", dir, name)
	}
}
