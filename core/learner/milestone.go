package learner

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WordMilestones are the counts of learned words worth celebrating.
var WordMilestones = []int{10, 25, 50, 100, 150, 200, 300, 400, 500, 650, 800, 1000, 1250, 1500, 2000}

type MilestoneKind string

const (
	MilestoneWords  MilestoneKind = "words"
	MilestoneLevel  MilestoneKind = "level"
	MilestoneLesson MilestoneKind = "lesson"
)

// Milestone is something reached for the first time. Its ID is stored, so it never
// changes.
type Milestone struct {
	ID        string
	Kind      MilestoneKind
	Count     int
	Level     string
	Course    int64
	Lesson    int
	ReachedAt time.Time
}

func WordsMilestone(n int) Milestone {
	return Milestone{ID: string(MilestoneWords) + ":" + strconv.Itoa(n), Kind: MilestoneWords, Count: n}
}

func LevelMilestone(level string) Milestone {
	return Milestone{ID: string(MilestoneLevel) + ":" + level, Kind: MilestoneLevel, Level: level}
}

func LessonMilestone(course int64, lesson int) Milestone {
	return Milestone{
		ID:   string(MilestoneLesson) + ":" + strconv.FormatInt(course, 10) + ":" + strconv.Itoa(lesson),
		Kind: MilestoneLesson, Course: course, Lesson: lesson,
	}
}

// ParseMilestone reads the ID of a stored milestone.
func ParseMilestone(id string) (Milestone, error) {
	parts := strings.Split(id, ":")
	switch MilestoneKind(parts[0]) {
	case MilestoneWords:
		if len(parts) == 2 {
			if n, err := strconv.Atoi(parts[1]); err == nil && n > 0 {
				return WordsMilestone(n), nil
			}
		}
	case MilestoneLevel:
		if len(parts) == 2 && parts[1] != "" {
			return LevelMilestone(parts[1]), nil
		}
	case MilestoneLesson:
		if len(parts) == 3 {
			course, errCourse := strconv.ParseInt(parts[1], 10, 64)
			lesson, errLesson := strconv.Atoi(parts[2])
			if errCourse == nil && errLesson == nil && lesson > 0 {
				return LessonMilestone(course, lesson), nil
			}
		}
	}
	return Milestone{}, fmt.Errorf("unknown milestone %q", id)
}

type MilestoneStore interface {
	// ReachMilestones returns only the IDs that are new.
	ReachMilestones(ctx context.Context, userID int64, ids []string, at time.Time) ([]string, error)
	Milestones(ctx context.Context, userID int64) (map[string]time.Time, error)
}
