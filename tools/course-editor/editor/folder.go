package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// BookSlot pairs one course file with its matching grammar rule file, if any.
type BookSlot struct {
	Key         string
	BookTitle   string
	CoursePath  string
	GrammarPath string
	Label       string
}

// ScanCourseDir inspects dir for course files (preferring dir/courses when
// present) and pairs them with grammar files under dir/grammar by normalized
// book title first, then by lowercase filename stem.
// Valid slots are returned alongside any file or catalog errors.
func ScanCourseDir(dir string) ([]BookSlot, error) {
	var issues []error
	var grammars []course.GrammarBookFile
	coursesDir := dir
	if info, err := os.Stat(filepath.Join(dir, "courses")); err == nil && info.IsDir() {
		coursesDir = filepath.Join(dir, "courses")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	grammarByTitle := map[string]string{}
	grammarByStem := map[string]string{}
	grammarDir := filepath.Join(dir, "grammar")
	if info, err := os.Stat(grammarDir); err == nil && info.IsDir() {
		entries, err := os.ReadDir(grammarDir)
		if err != nil {
			return nil, fmt.Errorf("read grammar dir %s: %w", grammarDir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
				continue
			}
			p := filepath.Join(grammarDir, e.Name())
			g, err := LoadGrammarFile(p)
			if err != nil {
				issues = append(issues, fmt.Errorf("%s: %w", p, err))
				continue
			}
			grammars = append(grammars, g)
			if norm := course.NormalizeBookTitle(g.Book); norm != "" {
				if _, exists := grammarByTitle[norm]; !exists {
					grammarByTitle[norm] = p
				}
			}
			stem := fileStem(e.Name())
			if _, exists := grammarByStem[stem]; !exists {
				grammarByStem[stem] = p
			}
		}
	} else if err != nil && !os.IsNotExist(err) {
		issues = append(issues, err)
	}

	entries, err := os.ReadDir(coursesDir)
	if err != nil {
		return nil, fmt.Errorf("read course dir %s: %w", coursesDir, err)
	}
	var slots []BookSlot
	for _, e := range entries {
		if e.IsDir() || !isCourseExt(filepath.Ext(e.Name())) {
			continue
		}
		p := filepath.Join(coursesDir, e.Name())
		book, err := LoadCourseFile(p)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", p, err))
			continue
		}
		grammarPath := grammarByTitle[course.NormalizeBookTitle(book.Book)]
		if grammarPath == "" {
			grammarPath = grammarByStem[fileStem(e.Name())]
		}
		label := fmt.Sprintf("%s — %s", filepath.Base(p), book.Book)
		if grammarPath != "" {
			label += " (+grammar)"
		}
		slots = append(slots, BookSlot{
			Key:         p,
			BookTitle:   book.Book,
			CoursePath:  p,
			GrammarPath: grammarPath,
			Label:       label,
		})
	}
	sort.Slice(slots, func(i, j int) bool {
		return slots[i].CoursePath < slots[j].CoursePath
	})
	if len(slots) == 0 {
		issues = append(issues, fmt.Errorf("no valid course files found in %s", coursesDir))
	}
	if _, err := course.NewGrammarCatalog(grammars...); err != nil {
		issues = append(issues, fmt.Errorf("%s: %w", grammarDir, err))
	}
	return slots, errors.Join(issues...)
}

func isCourseExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".json", ".csv", ".tsv":
		return true
	}
	return false
}

func fileStem(name string) string {
	return strings.ToLower(strings.TrimSuffix(name, filepath.Ext(name)))
}
