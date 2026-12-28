package editor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

type BookSlot struct {
	Key         string
	BookTitle   string
	CoursePath  string
	GrammarPath string
	Label       string
}

func ScanCourseDir(dir string) ([]BookSlot, error) {
	coursesDir := dir
	if info, err := os.Stat(filepath.Join(dir, "courses")); err == nil && info.IsDir() {
		coursesDir = filepath.Join(dir, "courses")
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	grammars, issues, err := scanGrammarDir(filepath.Join(dir, "grammar"))
	if err != nil {
		return nil, err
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
		slots = append(slots, BookSlot{Key: p, BookTitle: book.Book, CoursePath: p})
	}
	sort.Slice(slots, func(i, j int) bool {
		return slots[i].CoursePath < slots[j].CoursePath
	})
	pairGrammar(slots, grammars)
	if len(slots) == 0 {
		issues = append(issues, fmt.Errorf("no valid course files found in %s", coursesDir))
	}
	return slots, errors.Join(issues...)
}

type grammarFile struct {
	path string
	book course.GrammarBookFile
}

func scanGrammarDir(dir string) (files []grammarFile, issues []error, err error) {
	info, err := os.Stat(dir)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, []error{err}, nil
	}
	if !info.IsDir() {
		return nil, nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read grammar dir %s: %w", dir, err)
	}
	var books []course.GrammarBookFile
	byTitle := map[string]string{}
	for _, e := range entries {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".json") {
			continue
		}
		p := filepath.Join(dir, e.Name())
		g, err := LoadGrammarFile(p)
		if err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", p, err))
			continue
		}
		books = append(books, g)
		title := course.NormalizeBookTitle(g.Book)
		if first, exists := byTitle[title]; exists && title != "" {
			issues = append(issues, fmt.Errorf("%s: book %q already has its grammar in %s, and the editor opens only that file", p, g.Book, filepath.Base(first)))
			continue
		}
		byTitle[title] = p
		files = append(files, grammarFile{path: p, book: g})
	}
	if _, err := course.NewGrammarCatalog(books...); err != nil {
		issues = append(issues, fmt.Errorf("%s: %w", dir, err))
	}
	return files, issues, nil
}

func pairGrammar(slots []BookSlot, grammars []grammarFile) {
	taken := map[string]bool{}
	pair := func(matches func(BookSlot, grammarFile) bool) {
		for i := range slots {
			if slots[i].GrammarPath != "" {
				continue
			}
			for _, g := range grammars {
				if matches(slots[i], g) {
					slots[i].GrammarPath = g.path
					taken[g.path] = true
					break
				}
			}
		}
	}
	pair(func(s BookSlot, g grammarFile) bool {
		title := course.NormalizeBookTitle(g.book.Book)
		return title != "" && title == course.NormalizeBookTitle(s.BookTitle)
	})
	pair(func(s BookSlot, g grammarFile) bool {
		return !taken[g.path] && fileStem(filepath.Base(g.path)) == fileStem(filepath.Base(s.CoursePath))
	})
	for i := range slots {
		slots[i].Label = slotLabel(slots[i])
	}
}

func slotLabel(s BookSlot) string {
	label := fmt.Sprintf("%s — %s", filepath.Base(s.CoursePath), s.BookTitle)
	if s.GrammarPath != "" {
		label += " (+grammar)"
	}
	return label
}

func FindSlot(slots []BookSlot, coursePath string) (BookSlot, bool) {
	i := slices.IndexFunc(slots, func(s BookSlot) bool { return sameFile(s.CoursePath, coursePath) })
	if i < 0 {
		return BookSlot{}, false
	}
	return slots[i], true
}

func RememberGrammar(slots []BookSlot, coursePath, grammarPath string) {
	if grammarPath == "" || slices.ContainsFunc(slots, func(s BookSlot) bool { return sameFile(s.GrammarPath, grammarPath) }) {
		return
	}
	for i := range slots {
		if sameFile(slots[i].CoursePath, coursePath) {
			slots[i].GrammarPath = grammarPath
			slots[i].Label = slotLabel(slots[i])
		}
	}
}

func SuggestGrammarFile(folder, coursePath string) (dir, name string) {
	if folder != "" && coursePath != "" {
		dir = filepath.Join(folder, "grammar")
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir, fileStem(filepath.Base(coursePath)) + ".json"
		}
	}
	return "", "grammar.json"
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
