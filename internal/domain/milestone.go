package domain

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// WordMilestones are the counts of mastered words worth marking, smallest first.
var WordMilestones = []int{10, 25, 50, 100, 150, 200, 300, 400, 500, 650, 800, 1000, 1250, 1500, 2000}

// MilestoneKind names what a milestone counts.
type MilestoneKind string

const (
	// MilestoneWords is a count of mastered words.
	MilestoneWords MilestoneKind = "words"
	// MilestoneLevel is every word of a JLPT word list mastered.
	MilestoneLevel MilestoneKind = "level"
	// MilestoneLesson is a textbook lesson finished.
	MilestoneLesson MilestoneKind = "lesson"
)

// Milestone is a point of progress the learner reached. Its ID is the stored
// form; the other fields say what it was.
type Milestone struct {
	ID   string
	Kind MilestoneKind
	// Count is the number of words, for MilestoneWords.
	Count int
	// Set is the word list, for MilestoneLevel.
	Set WordSet
	// Course and Lesson name the lesson, for MilestoneLesson.
	Course int64
	Lesson int
	// ReachedAt is when it was first reached; zero when it was reached before
	// milestones were kept.
	ReachedAt time.Time
}

// WordsMilestone is the milestone of n mastered words.
func WordsMilestone(n int) Milestone {
	return Milestone{ID: string(MilestoneWords) + ":" + strconv.Itoa(n), Kind: MilestoneWords, Count: n}
}

// LevelMilestone is the milestone of every word of set mastered.
func LevelMilestone(set WordSet) Milestone {
	return Milestone{ID: string(MilestoneLevel) + ":" + string(set), Kind: MilestoneLevel, Set: set}
}

// LessonMilestone is the milestone of a textbook lesson finished.
func LessonMilestone(course int64, lesson int) Milestone {
	return Milestone{
		ID:   string(MilestoneLesson) + ":" + strconv.FormatInt(course, 10) + ":" + strconv.Itoa(lesson),
		Kind: MilestoneLesson, Course: course, Lesson: lesson,
	}
}

// ParseMilestone reads a stored milestone ID back.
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
			return LevelMilestone(WordSet(parts[1])), nil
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

// MilestoneStore keeps the milestones each learner has reached.
type MilestoneStore interface {
	// ReachMilestones keeps the first time each of ids was reached, at, and
	// returns the ids reached for the first time. For a learner who had
	// progress before milestones were kept, the first call keeps every id
	// without a time and returns none, so old progress is not announced as new.
	ReachMilestones(ctx context.Context, userID int64, ids []string, at time.Time) ([]string, error)
	// Milestones lists userID's reached milestone ids with the time each was
	// reached, zero for those kept without one.
	Milestones(ctx context.Context, userID int64) (map[string]time.Time, error)
}
