// Package courseimport reads a folder of course files into a learner's courses.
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
)

// Importer holds the app's side of an import. Rules are its checks on a lesson, Build matches
// the words to its word list, usually with course.Build, and Key says which of the rest can be
// drilled.
type Importer struct {
	Store course.Store
	Rules course.LessonRules
	Build func(course.Import) course.Course
	Key   course.EntryKey
}

// Result counts what was read. Matched words are in the app's word list, Own words drill on
// their own, and Failed holds one line for each file left out.
type Result struct {
	Files   int
	Lessons int
	Words   int
	Matched int
	Own     int
	Failed  []string
}

// Dir imports every course file under dir. A file it cannot read or save goes to Result.Failed
// and does not stop the rest.
func (im Importer) Dir(ctx context.Context, userID int64, dir string) (Result, error) {
	return im.files(ctx, userID, os.DirFS(dir))
}

func (im Importer) files(ctx context.Context, userID int64, fsys fs.FS) (Result, error) {
	var res Result
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", p, err))
			return nil
		}
		if d.IsDir() || !IsCourseFile(p) {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := im.file(ctx, userID, fsys, p, &res); err != nil {
			res.Failed = append(res.Failed, fmt.Sprintf("%s: %v", p, err))
		}
		return nil
	})
	if err != nil {
		return res, fmt.Errorf("courseimport: %w", err)
	}
	return res, nil
}

func (im Importer) file(ctx context.Context, userID int64, fsys fs.FS, p string, res *Result) error {
	f, err := fsys.Open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	parsed, err := course.Parse(f, im.Rules)
	if err != nil {
		return err
	}
	built := im.Build(parsed)
	if _, err := im.Store.SaveCourse(ctx, userID, built, !parsed.Partial); err != nil {
		return err
	}
	res.Files++
	for _, l := range built.Lessons {
		res.Lessons++
		for _, e := range l.Entries {
			res.Words++
			if e.ItemKey != "" {
				res.Matched++
			} else if im.Key(e) != "" {
				res.Own++
			}
		}
	}
	return nil
}

// AtStartup imports dir and logs the result, so a bad file never keeps the server from
// starting. It does nothing without a dir or with a negative account ID.
func (im Importer) AtStartup(ctx context.Context, userID int64, dir string) {
	if strings.TrimSpace(dir) == "" || userID < 0 {
		return
	}
	res, err := im.Dir(ctx, userID, dir)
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

// IsCourseFile goes by the file name alone.
func IsCourseFile(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".json", ".csv", ".tsv":
		return true
	}
	return false
}
