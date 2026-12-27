package courseimport

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

type Result struct {
	Files   int
	Lessons int
	Words   int
	Matched int
	Own     int
	Failed  []string
}

func ImportDir(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, dir string) (Result, error) {
	return ImportDirFor(ctx, store, catalog, userID, dir, jpcourse.LessonRules)
}

func ImportDirFor(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, dir string, rules course.LessonRules) (Result, error) {
	return importFS(ctx, store, catalog, userID, os.DirFS(dir), rules)
}

func importFS(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, fsys fs.FS, rules course.LessonRules) (Result, error) {
	var res Result
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", p, err))
			return nil
		}
		if d.IsDir() || !courseFile(p) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := importFile(ctx, store, catalog, userID, fsys, p, rules, &res); err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", p, err))
		}
		return nil
	})
	if err != nil {
		return res, fmt.Errorf("courseimport: %w", err)
	}
	return res, nil
}

func importFile(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, fsys fs.FS, p string, rules course.LessonRules, res *Result) error {
	f, err := fsys.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	parsed, err := course.Parse(f, rules)
	if err != nil {
		return err
	}
	built := catalog.BuildCourse(parsed)
	if _, err := store.SaveCourse(ctx, userID, built, !parsed.Partial); err != nil {
		return err
	}
	res.Files++
	for _, l := range built.Lessons {
		res.Lessons++
		for _, e := range l.Entries {
			res.Words++
			if e.ItemKey != "" {
				res.Matched++
			} else if _, ok := domain.OwnWord(e); ok {
				res.Own++
			}
		}
	}
	return nil
}

func AtStartup(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, dir string) {
	if userID <= 0 {
		if strings.TrimSpace(dir) == "" {
			return
		}
		slog.WarnContext(ctx, "course import skipped: set NIHONGO_COURSES_USER_ID or ADMIN_USER_ID to the account that owns the courses", "dir", dir)
		return
	}
	AtStartupFor(ctx, store, catalog, userID, dir, jpcourse.LessonRules)
}

func AtStartupFor(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64, dir string, rules course.LessonRules) {
	if strings.TrimSpace(dir) == "" || userID < 0 {
		return
	}
	res, err := ImportDirFor(ctx, store, catalog, userID, dir, rules)
	if err != nil {
		slog.ErrorContext(ctx, "course import failed", "dir", dir, "error", err)
		return
	}
	for _, f := range res.Failed {
		slog.WarnContext(ctx, "course file skipped", "reason", f)
	}
	slog.InfoContext(ctx, "imported courses", "dir", dir, "user_id", userID,
		"files", res.Files, "lessons", res.Lessons, "words", res.Words, "matched", res.Matched, "own", res.Own, "failed", len(res.Failed))
}

func courseFile(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".json", ".csv", ".tsv":
		return true
	}
	return false
}
