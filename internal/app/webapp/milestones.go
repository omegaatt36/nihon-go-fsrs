package webapp

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// milestoneView is one reached milestone as the pages show it.
type milestoneView struct {
	Kind domain.MilestoneKind
	// Count is the number of mastered words.
	Count int `json:",omitempty"`
	// Level names a word list, such as N5.
	Level string `json:",omitempty"`
	// Lesson and Volume name a textbook lesson, and Book its series.
	Lesson int    `json:",omitempty"`
	Volume int    `json:",omitempty"`
	Book   string `json:",omitempty"`
	// ReachedAt is empty for a milestone reached before milestones were kept.
	ReachedAt *time.Time `json:",omitempty"`
}

// milestonesView lists the milestones reached, newest first, and the next word count to reach.
type milestonesView struct {
	Reached []milestoneView
	// Words is the learner's mastered word count and Next the next count
	// worth marking; Next is 0 past the last one.
	Words int
	Next  int
}

// reachedNow lists the milestones the learner's progress reaches now, with
// the courses that lesson milestones name and the mastered word count.
func (h *Handler) reachedNow(ctx context.Context, userID int64) (ids []string, courses map[int64]course.Course, words int, ok bool) {
	learned, err := h.scheduler.LearnedKeys(ctx, userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(ctx, "failed to load mastered words for milestones", "error", err)
		return nil, nil, 0, false
	}
	// Words marked known are left out: a milestone counts what the schedule saw learned.
	words = len(learned)
	for _, n := range domain.WordMilestones {
		if words >= n {
			ids = append(ids, domain.WordsMilestone(n).ID)
		}
	}

	p, ok := h.loadWordProgress(ctx, userID)
	if !ok {
		return ids, nil, words, true
	}
	for _, set := range trackLevels {
		keys := h.vocabPoolKeys[set]
		if learned, _, _ := p.Count(keys); len(keys) > 0 && learned == len(keys) {
			ids = append(ids, domain.LevelMilestone(set).ID)
		}
	}

	list, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for milestones", "error", err)
		return ids, nil, words, true
	}
	courses = make(map[int64]course.Course, len(list))
	knowsSentence := h.learnedSentences(ctx, userID)
	for _, c := range list {
		if len(c.Lessons) == 0 {
			continue
		}
		courses[c.ID] = c
		checks := h.lessonChecksFor(ctx, userID, c.ID)
		reached := c.Reached().Number
		for _, lesson := range c.Lessons {
			if lesson.Number > reached {
				break
			}
			if checks[lesson.Number].Passed() || c.CanDo(lesson.Number, domain.CourseEntryKey, p.IsLearned, knowsSentence).Done {
				ids = append(ids, domain.LessonMilestone(c.ID, lesson.Number).ID)
			}
		}
	}
	return ids, courses, words, true
}

// reachMilestones keeps the milestones reached now and returns those reached
// for the first time, for the summary to announce.
func (h *Handler) reachMilestones(ctx context.Context, userID int64, now time.Time) []milestoneView {
	if h.milestones == nil || h.scheduler == nil {
		return nil
	}
	ids, courses, _, ok := h.reachedNow(ctx, userID)
	if !ok {
		return nil
	}
	fresh, err := h.milestones.ReachMilestones(ctx, userID, ids, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to keep milestones", "error", err)
		return nil
	}
	views := make([]milestoneView, 0, len(fresh))
	for _, id := range fresh {
		if v, ok := describeMilestone(id, now, courses); ok {
			views = append(views, v)
		}
	}
	return views
}

// milestoneList keeps the milestones reached now, so the list is current even
// when they were reached outside a round, and lists every one reached.
func (h *Handler) milestoneList(ctx context.Context, userID int64, now time.Time) *milestonesView {
	if h.milestones == nil || h.scheduler == nil {
		return nil
	}
	ids, courses, words, ok := h.reachedNow(ctx, userID)
	if !ok {
		return nil
	}
	if _, err := h.milestones.ReachMilestones(ctx, userID, ids, now); err != nil {
		slog.WarnContext(ctx, "failed to keep milestones", "error", err)
	}
	stored, err := h.milestones.Milestones(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load milestones", "error", err)
		return nil
	}
	v := &milestonesView{Reached: []milestoneView{}, Words: words}
	for _, n := range domain.WordMilestones {
		if words < n {
			v.Next = n
			break
		}
	}
	for id, at := range stored {
		if m, ok := describeMilestone(id, at, courses); ok {
			v.Reached = append(v.Reached, m)
		}
	}
	sortMilestones(v.Reached)
	return v
}

// sortMilestones puts the newest first; those kept without a time list the
// larger counts and later lessons first.
func sortMilestones(ms []milestoneView) {
	slices.SortFunc(ms, func(a, b milestoneView) int {
		if c := cmp.Compare(reachedUnix(b), reachedUnix(a)); c != 0 {
			return c
		}
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(b.Volume, a.Volume), cmp.Compare(b.Lesson, a.Lesson))
	})
}

// courseMap is the learner's courses by id, empty when they cannot be read.
func (h *Handler) courseMap(ctx context.Context, userID int64) map[int64]course.Course {
	list, err := h.loadCourses(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load courses for milestones", "error", err)
		return map[int64]course.Course{}
	}
	out := make(map[int64]course.Course, len(list))
	for _, c := range list {
		out[c.ID] = c
	}
	return out
}

func reachedUnix(v milestoneView) int64 {
	if v.ReachedAt == nil {
		return 0
	}
	return v.ReachedAt.Unix()
}

// describeMilestone turns a stored milestone into its view; ok is false when
// it names a course the learner has since removed, or no longer parses.
func describeMilestone(id string, at time.Time, courses map[int64]course.Course) (milestoneView, bool) {
	m, err := domain.ParseMilestone(id)
	if err != nil {
		return milestoneView{}, false
	}
	v := milestoneView{Kind: m.Kind, Count: m.Count}
	if !at.IsZero() {
		v.ReachedAt = &at
	}
	switch m.Kind {
	case domain.MilestoneLevel:
		v.Level = m.Set.Label()
	case domain.MilestoneLesson:
		c, ok := courses[m.Course]
		if !ok {
			return milestoneView{}, false
		}
		name, volume := course.SeriesOf(c)
		v.Lesson, v.Volume, v.Book = m.Lesson, volume, cmp.Or(name, c.Title)
	}
	return v, true
}
