package domain

import (
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
)

// courseColumns are the headers a course table may use. Every row names its
// book and lesson; type is "word" (the default) or "example".
var courseColumns = map[string]bool{
	"book": true, "lesson": true, "title": true, "type": true,
	"ja": true, "kana": true, "zh": true, "pos": true,
}

// parseCourseTable reads a spreadsheet export: a header row, then one word or
// example sentence per row. A tab in the header line makes it TSV, otherwise
// it is CSV. The lessons it names replace only those lessons, like a JSON
// array of lessons.
func parseCourseTable(text string) (CourseImport, error) {
	header, _, _ := strings.Cut(text, "\n")
	r := csv.NewReader(strings.NewReader(text))
	if strings.Contains(header, "\t") {
		r.Comma = '\t'
	} else {
		// Only for CSV: in TSV a leading tab would swallow an empty field.
		r.TrimLeadingSpace = true
	}
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return CourseImport{}, fmt.Errorf("%w: %w", ErrCourseInvalid, err)
	}
	if len(rows) < 2 {
		return CourseImport{}, fmt.Errorf("%w: a table needs a header row and at least one row", ErrCourseInvalid)
	}
	col := map[string]int{}
	for i, name := range rows[0] {
		name = strings.ToLower(strings.TrimSpace(name))
		if !courseColumns[name] {
			return CourseImport{}, fmt.Errorf("%w: unknown column %q", ErrCourseInvalid, name)
		}
		col[name] = i
	}
	for _, name := range []string{"book", "lesson", "ja"} {
		if _, ok := col[name]; !ok {
			return CourseImport{}, fmt.Errorf("%w: the header needs a %s column", ErrCourseInvalid, name)
		}
	}
	field := func(row []string, name string) string {
		i, ok := col[name]
		if !ok || i >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[i])
	}
	in := CourseImport{Partial: true}
	index := map[int]int{}
	for n, row := range rows[1:] {
		line := n + 2
		if strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		book := field(row, "book")
		switch {
		case in.Book == "":
			in.Book = book
		case book != in.Book:
			return CourseImport{}, &CourseFieldError{Field: "book", Row: line, detail: fmt.Sprintf("row %d names another book; one file holds one book", line)}
		}
		number, err := strconv.Atoi(field(row, "lesson"))
		if err != nil {
			return CourseImport{}, &CourseFieldError{Field: "lesson", Row: line, detail: fmt.Sprintf("row %d has no lesson number", line)}
		}
		i, ok := index[number]
		if !ok {
			i = len(in.Lessons)
			index[number] = i
			in.Lessons = append(in.Lessons, CourseFileLesson{Lesson: number})
		}
		l := &in.Lessons[i]
		if l.Title == "" {
			l.Title = field(row, "title")
		}
		switch kind := strings.ToLower(field(row, "type")); kind {
		case "", "word":
			l.Words = append(l.Words, CourseFileWord{JA: field(row, "ja"), Kana: field(row, "kana"), ZH: field(row, "zh"), POS: field(row, "pos")})
		case "example":
			l.Examples = append(l.Examples, CourseFileExample{JA: field(row, "ja"), ZH: field(row, "zh")})
		default:
			return CourseImport{}, &CourseFieldError{Field: "type", Row: line, detail: fmt.Sprintf("row %d has type %q; use word or example", line, kind)}
		}
	}
	return in, nil
}
