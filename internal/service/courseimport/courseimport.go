// Package courseimport loads textbook course files from a directory into one
// learner's courses, so a deployment can keep its own textbooks without
// uploading them through the UI.
package courseimport

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Result counts what one ImportDir run stored. Failed lists the files that
// could not be read, parsed or saved, with the reason.
type Result struct {
	Files   int
	Lessons int
	Words   int
	Matched int
	// Own counts the words drilled from the textbook's own reading and meaning.
	Own    int
	Failed []string
}

// ImportDir imports every .json, .csv and .tsv file under dir for userID, in
// lexical path order. Each file goes through the same parser and matching as
// an upload: a whole-book file replaces that book's lessons, a lesson file or
// table replaces only its lessons. The lesson the learner reached is kept, and
// progress lives on the drilled words' keys, so running it at every start is
// safe.
// A bad file is skipped and reported; only an unreadable dir is an error.
func ImportDir(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, dir string) (Result, error) {
	return ImportDirFor(ctx, store, catalog, userID, dir, domain.JapaneseLessonRules)
}

// ImportDirFor is ImportDir for a language whose course checks are rules, as
// domain.ParseCourseFor takes them.
func ImportDirFor(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, dir string, rules domain.LessonRules) (Result, error) {
	return importFS(ctx, store, catalog, userID, os.DirFS(dir), rules)
}

func importFS(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, fsys fs.FS, rules domain.LessonRules) (Result, error) {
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

func importFile(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, fsys fs.FS, p string, rules domain.LessonRules, res *Result) error {
	f, err := fsys.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	parsed, err := domain.ParseCourseFor(f, rules)
	if err != nil {
		return err
	}
	course := catalog.BuildCourse(parsed)
	if _, err := store.SaveCourse(ctx, userID, course, !parsed.Partial); err != nil {
		return err
	}
	res.Files++
	for _, l := range course.Lessons {
		res.Lessons++
		for _, e := range l.Entries {
			res.Words++
			if e.ItemKey != "" {
				res.Matched++
			} else if _, ok := e.OwnWord(); ok {
				res.Own++
			}
		}
	}
	return nil
}

// AtStartup runs ImportDir when dir is set and logs the outcome. A missing user
// or a failed import is logged and never stops the app.
func AtStartup(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, dir string) {
	if userID <= 0 {
		if strings.TrimSpace(dir) == "" {
			return
		}
		slog.WarnContext(ctx, "course import skipped: set NIHONGO_COURSES_USER_ID or ADMIN_TELEGRAM_ID to the Telegram ID that owns the courses", "dir", dir)
		return
	}
	AtStartupFor(ctx, store, catalog, userID, dir, domain.JapaneseLessonRules)
}

// AtStartupFor imports for an account resolved by the caller. The English
// development account can have ID zero, unlike a Telegram account.
func AtStartupFor(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64, dir string, rules domain.LessonRules) {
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
