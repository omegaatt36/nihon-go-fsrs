package server

import (
	"context"
	"log/slog"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/jpcourse"
)

func (c *Config) ImportCourses(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64) {
	if userID <= 0 {
		if strings.TrimSpace(c.CoursesDir) == "" {
			return
		}
		slog.WarnContext(ctx, "course import skipped: set NIHONGO_COURSES_USER_ID or ADMIN_USER_ID to the account that owns the courses", "dir", c.CoursesDir)
		return
	}
	courseimport.Importer{
		Store: store, Rules: jpcourse.LessonRules, Build: catalog.BuildCourse, Key: domain.CourseEntryKey,
	}.AtStartup(ctx, userID, c.CoursesDir)
}
