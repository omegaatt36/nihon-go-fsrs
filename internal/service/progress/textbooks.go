// Package progress answers where a learner stands: today's work, the
// textbook lesson they are in and what they keep missing. The home page and
// the agent endpoint both read it, so the two never disagree.
package progress

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// CourseReader reads a learner's imported textbooks.
type CourseReader interface {
	Courses(ctx context.Context, userID int64) ([]course.Summary, error)
	Course(ctx context.Context, userID, id int64) (course.Course, bool, error)
}

// PreferenceReader reads the study preferences the browser saved for a learner.
type PreferenceReader interface {
	LearnerPreferences(ctx context.Context, userID int64) (domain.LearnerPreferences, bool, error)
}

// Textbooks resolves a learner's textbooks and which one the home page
// focuses on.
type Textbooks struct {
	courses CourseReader
	prefs   PreferenceReader
}

// NewTextbooks builds Textbooks. A nil courses means the learner has no
// textbook; a nil prefs means the focus is always the first series.
func NewTextbooks(courses CourseReader, prefs PreferenceReader) *Textbooks {
	return &Textbooks{courses: courses, prefs: prefs}
}

// Courses loads every course of userID in import order.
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

// Focus is the home track the browser saved as the learner's focus; empty
// when there is none or it cannot be read.
func (t *Textbooks) Focus(ctx context.Context, userID int64) string {
	if t.prefs == nil {
		return ""
	}
	prefs, found, err := t.prefs.LearnerPreferences(ctx, userID)
	if err != nil || !found {
		return ""
	}
	var p struct {
		Focus string `json:"focus"`
	}
	if json.Unmarshal(prefs.Prefs, &p) != nil {
		return ""
	}
	return p.Focus
}

// FocusedSeries returns the textbook series that is the learner's home
// focus; ok is false when the focus is a word list or the learner has no
// textbook. An empty focus means the first series, as on the home page.
func (t *Textbooks) FocusedSeries(ctx context.Context, userID int64) (series course.Series, ok bool, err error) {
	courses, err := t.Courses(ctx, userID)
	if err != nil {
		return course.Series{}, false, err
	}
	all := course.GroupSeries(courses)
	if len(all) == 0 {
		return course.Series{}, false, nil
	}
	focus := t.Focus(ctx, userID)
	if focus == "" {
		return all[0], true, nil
	}
	i := slices.IndexFunc(all, func(s course.Series) bool { return seriesNamed(s, focus) })
	if i < 0 {
		return course.Series{}, false, nil
	}
	return all[i], true, nil
}

// CourseTrackID is the home track ID of one textbook volume.
func CourseTrackID(id int64) string {
	return "course:" + strconv.FormatInt(id, 10)
}

// SeriesTrackID is the home track ID of a textbook series with more than one volume.
func SeriesTrackID(name string) string {
	return "series:" + name
}

// seriesNamed reports whether a home track ID names s: its series track, or
// the course track of one of its volumes.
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
