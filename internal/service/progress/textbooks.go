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

type CourseReader interface {
	Courses(ctx context.Context, userID int64) ([]course.Summary, error)
	Course(ctx context.Context, userID, id int64) (course.Course, bool, error)
}

type PreferenceReader interface {
	LearnerPreferences(ctx context.Context, userID int64) (domain.LearnerPreferences, bool, error)
}

type Textbooks struct {
	courses CourseReader
	prefs   PreferenceReader
}

func NewTextbooks(courses CourseReader, prefs PreferenceReader) *Textbooks {
	return &Textbooks{courses: courses, prefs: prefs}
}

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

func CourseTrackID(id int64) string {
	return "course:" + strconv.FormatInt(id, 10)
}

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
