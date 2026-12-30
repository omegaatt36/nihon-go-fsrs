package progress

import (
	"context"
	"fmt"
	"slices"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
)

// CourseReader reads a learner's courses. A course.Store is one.
type CourseReader interface {
	Courses(ctx context.Context, userID int64) ([]course.Summary, error)
	Course(ctx context.Context, userID, id int64) (course.Course, bool, error)
}

// Focus returns the track the learner chose to study, as CourseTrackID or SeriesTrackID
// write it. An empty focus means none was chosen.
type Focus func(ctx context.Context, userID int64) string

// Textbooks finds the courses a learner studies and the series in focus.
type Textbooks struct {
	courses CourseReader
	focus   Focus
}

// NewTextbooks accepts nil courses for an app without any, and a nil focus for one that
// always follows the first series.
func NewTextbooks(courses CourseReader, focus Focus) *Textbooks {
	return &Textbooks{courses: courses, focus: focus}
}

// Courses returns the learner's courses with their lessons.
func (t *Textbooks) Courses(ctx context.Context, userID int64) ([]course.Course, error) {
	if t.courses == nil {
		return nil, nil
	}
	summaries, err := t.courses.Courses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list courses: %w", err)
	}
	courses := make([]course.Course, 0, len(summaries))
	for _, s := range summaries {
		c, found, err := t.courses.Course(ctx, userID, s.ID)
		if err != nil {
			return nil, fmt.Errorf("load course %d: %w", s.ID, err)
		}
		if found {
			courses = append(courses, c)
		}
	}
	return courses, nil
}

// FocusedSeries returns the series in focus, or the first one without a focus. A focus
// on something other than a course has no series.
func (t *Textbooks) FocusedSeries(ctx context.Context, userID int64) (series course.Series, ok bool, err error) {
	courses, err := t.Courses(ctx, userID)
	if err != nil {
		return course.Series{}, false, err
	}
	all := course.GroupSeries(courses)
	if len(all) == 0 {
		return course.Series{}, false, nil
	}
	var focus string
	if t.focus != nil {
		focus = t.focus(ctx, userID)
	}
	if focus == "" {
		return all[0], true, nil
	}
	i := slices.IndexFunc(all, func(s course.Series) bool { return seriesNamed(s, focus) })
	if i < 0 {
		return course.Series{}, false, nil
	}
	return all[i], true, nil
}

// CourseTrackID names a single course as a focus.
func CourseTrackID(id int64) string {
	return "course:" + strconv.FormatInt(id, 10)
}

// SeriesTrackID names a series of courses as a focus.
func SeriesTrackID(name string) string {
	return "series:" + name
}

func seriesNamed(s course.Series, id string) bool {
	if id == SeriesTrackID(s.Name) {
		return true
	}
	for _, c := range s.Volumes {
		if id == CourseTrackID(c.ID) {
			return true
		}
	}
	return false
}
