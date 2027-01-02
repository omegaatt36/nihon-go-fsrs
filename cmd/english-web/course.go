package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

//go:embed courses/work-english.json
var workEnglish []byte

//go:embed courses/work-english-grammar.json
var workEnglishRules []byte

func workEnglishGrammar() (*course.GrammarCatalog, error) {
	file, err := course.ParseGrammarFile(bytes.NewReader(workEnglishRules))
	if err != nil {
		return nil, fmt.Errorf("parse the built-in grammar: %w", err)
	}
	return course.NewGrammarCatalog(file)
}

func importWorkEnglish(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64) error {
	parsed, err := course.Parse(bytes.NewReader(workEnglish), englishForMandarin.CourseRules)
	if err != nil {
		return fmt.Errorf("parse the built-in course: %w", err)
	}
	courses, err := store.Courses(ctx, userID)
	if err != nil {
		return fmt.Errorf("list courses: %w", err)
	}
	removed := len(courses) > 0 && !slices.ContainsFunc(courses, func(c course.Summary) bool { return c.Title == parsed.Book })
	if removed {
		return nil
	}
	if _, err := store.SaveCourse(ctx, userID, catalog.BuildCourse(parsed), true); err != nil {
		return fmt.Errorf("save the built-in course: %w", err)
	}
	return nil
}
