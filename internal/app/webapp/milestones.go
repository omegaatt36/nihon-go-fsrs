package webapp

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

type milestoneView struct {
	Kind      learner.MilestoneKind
	Count     int        `json:",omitempty"`
	Level     string     `json:",omitempty"`
	Lesson    int        `json:",omitempty"`
	Volume    int        `json:",omitempty"`
	Book      string     `json:",omitempty"`
	ReachedAt *time.Time `json:",omitempty"`
}

type milestonesView struct {
	Reached []milestoneView
	Words   int
	Next    int
}

func (h *Handler) reachedNow(ctx context.Context, userID int64) (ids []string, courses map[int64]course.Course, words int, ok bool) {
	learned, err := h.scheduler.LearnedKeys(ctx, userID, h.words.Kind)
	if err != nil {
		slog.WarnContext(ctx, "failed to load mastered words for milestones", "error", err)
		return nil, nil, 0, false
	}
	words = len(learned)
	for _, n := range learner.WordMilestones {
		if words >= n {
			ids = append(ids, learner.WordsMilestone(n).ID)
		}
	}

	p, ok := h.loadWordProgress(ctx, userID)
	if !ok {
		return ids, nil, words, true
	}
	for _, level := range h.wordLevels {
		if learned, _, _ := p.Count(level.Keys); level.Tracked && len(level.Keys) > 0 && learned == len(level.Keys) {
			ids = append(ids, learner.LevelMilestone(level.ID).ID)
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
			if checks[lesson.Number].Passed() || c.CanDo(lesson.Number, h.words.Key, p.IsLearned, knowsSentence).Done {
				ids = append(ids, learner.LessonMilestone(c.ID, lesson.Number).ID)
			}
		}
	}
	return ids, courses, words, true
}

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
		if v, ok := h.describeMilestone(id, now, courses); ok {
			views = append(views, v)
		}
	}
	return views
}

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
	for _, n := range learner.WordMilestones {
		if words < n {
			v.Next = n
			break
		}
	}
	for id, at := range stored {
		if m, ok := h.describeMilestone(id, at, courses); ok {
			v.Reached = append(v.Reached, m)
		}
	}
	sortMilestones(v.Reached)
	return v
}

func sortMilestones(ms []milestoneView) {
	slices.SortFunc(ms, func(a, b milestoneView) int {
		if c := cmp.Compare(reachedUnix(b), reachedUnix(a)); c != 0 {
			return c
		}
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(b.Volume, a.Volume), cmp.Compare(b.Lesson, a.Lesson))
	})
}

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

func (h *Handler) describeMilestone(id string, at time.Time, courses map[int64]course.Course) (milestoneView, bool) {
	m, err := learner.ParseMilestone(id)
	if err != nil {
		return milestoneView{}, false
	}
	v := milestoneView{Kind: m.Kind, Count: m.Count}
	if !at.IsZero() {
		v.ReachedAt = &at
	}
	switch m.Kind {
	case learner.MilestoneLevel:
		i := slices.IndexFunc(h.wordLevels, func(l webpart.WordLevel) bool { return l.ID == m.Level })
		if i < 0 {
			return milestoneView{}, false
		}
		v.Level = h.wordLevels[i].Label
	case learner.MilestoneLesson:
		c, ok := courses[m.Course]
		if !ok {
			return milestoneView{}, false
		}
		name, volume := course.SeriesOf(c)
		v.Lesson, v.Volume, v.Book = m.Lesson, volume, cmp.Or(name, c.Title)
	}
	return v, true
}
