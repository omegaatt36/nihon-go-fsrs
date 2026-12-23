package progress

import (
	"context"
	"encoding/json"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// stubCourses serves a fixed list of courses for every learner.
type stubCourses struct {
	courses []course.Course
	err     error
}

func (s stubCourses) Courses(context.Context, int64) ([]course.Summary, error) {
	if s.err != nil {
		return nil, s.err
	}
	out := make([]course.Summary, 0, len(s.courses))
	for _, c := range s.courses {
		out = append(out, course.Summary{ID: c.ID, Title: c.Title})
	}
	return out, nil
}

func (s stubCourses) Course(_ context.Context, _, id int64) (course.Course, bool, error) {
	for _, c := range s.courses {
		if c.ID == id {
			return c, true, nil
		}
	}
	return course.Course{}, false, nil
}

// stubPreferences serves a saved home focus.
type stubPreferences struct{ focus string }

func (s stubPreferences) LearnerPreferences(context.Context, int64) (domain.LearnerPreferences, bool, error) {
	if s.focus == "" {
		return domain.LearnerPreferences{}, false, nil
	}
	prefs, err := json.Marshal(map[string]string{"focus": s.focus})
	return domain.LearnerPreferences{Prefs: prefs}, true, err
}

// stubSchedule serves preset progress for one learner.
type stubSchedule struct {
	due        map[study.ItemKind]int
	streak     int
	plan       study.DailyPlan
	answers    []study.AnswerRecord
	daily      []study.DailyAnswerCount
	missed     []study.Progress
	learned    map[string]struct{}
	introduced map[string]struct{}
	marks      map[string]string
}

func (s stubSchedule) DueCounts(context.Context, int64, time.Time) (map[study.ItemKind]int, error) {
	return s.due, nil
}

func (s stubSchedule) Streak(context.Context, int64, time.Time) (int, error) { return s.streak, nil }

func (s stubSchedule) DailyPlan(context.Context, int64, time.Time) (study.DailyPlan, bool, error) {
	return s.plan, true, nil
}

func (s stubSchedule) AnswersSince(context.Context, int64, time.Time) ([]study.AnswerRecord, error) {
	return s.answers, nil
}

func (s stubSchedule) DailyAnswers(context.Context, int64, time.Time, int) ([]study.DailyAnswerCount, error) {
	return s.daily, nil
}

func (s stubSchedule) MostMissed(context.Context, int64, study.ItemKind, int) ([]study.Progress, error) {
	return s.missed, nil
}

func (s stubSchedule) LearnedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return s.learned, nil
}

func (s stubSchedule) IntroducedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return s.introduced, nil
}

func (s stubSchedule) MarksFor(context.Context, int64) map[string]string { return s.marks }

// textbook builds a synthetic course whose lessons each teach the given words,
// written as "kanji\tkana" keys.
func textbook(id int64, title string, current int, lessons ...[]string) course.Course {
	c := course.Course{ID: id, Title: title, CurrentLesson: current}
	for i, words := range lessons {
		l := course.Lesson{Number: i + 1, Title: "Lesson " + string(rune('A'+i))}
		for _, key := range words {
			l.Entries = append(l.Entries, course.Entry{ItemKey: key})
		}
		c.Lessons = append(c.Lessons, l)
	}
	return c
}
