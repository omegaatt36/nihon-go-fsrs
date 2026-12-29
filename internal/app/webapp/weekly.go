package webapp

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	weeksShown       = 8
	recapDays        = 3
	comebackGap      = 3 * 24 * time.Hour
	comebackLookback = 60 * 24 * time.Hour
)

type weekView struct {
	Start    string
	Days     int
	Met      int
	Learned  int
	Reviews  int
	Recalled int
}

type weeklyRecapView struct {
	Week       weekView
	Milestones []milestoneView `json:",omitempty"`
	Comeback   string          `json:",omitempty"`
}

func summarizeWeeks(mondays []time.Time, days []string, answers []study.AnswerRecord, learnedAt map[string]time.Time) []weekView {
	weeks := make([]weekView, len(mondays))
	active := make(map[string]struct{}, len(days))
	for _, d := range days {
		active[d] = struct{}{}
	}
	type item struct {
		kind study.ItemKind
		key  string
	}
	met := make([]map[item]struct{}, len(mondays))
	for i, monday := range mondays {
		weeks[i].Start = monday.Format(time.DateOnly)
		met[i] = make(map[item]struct{})
		for d := range 7 {
			if _, ok := active[monday.AddDate(0, 0, d).Format(time.DateOnly)]; ok {
				weeks[i].Days++
			}
		}
	}
	weekOf := func(t time.Time) int {
		for i, monday := range mondays {
			if !t.Before(monday) && t.Before(monday.AddDate(0, 0, 7)) {
				return i
			}
		}
		return -1
	}
	for _, a := range answers {
		i := weekOf(a.AnsweredAt)
		if i < 0 || a.ItemKind == domain.ItemShadow {
			continue
		}
		if a.IsNew {
			met[i][item{a.ItemKind, a.ItemKey}] = struct{}{}
		}
		if !a.PreviousAt.IsZero() {
			weeks[i].Reviews++
			if a.Correct {
				weeks[i].Recalled++
			}
		}
	}
	for i := range weeks {
		weeks[i].Met = len(met[i])
	}
	for _, at := range learnedAt {
		if i := weekOf(at); i >= 0 {
			weeks[i].Learned++
		}
	}
	return weeks
}

func comebackWord(answers []study.AnswerRecord, words study.ItemKind, start, end time.Time) string {
	missed := make(map[string]bool)
	candidate := make(map[string]time.Duration)
	for _, a := range answers {
		if a.ItemKind != words || !a.AnsweredAt.Before(end) {
			continue
		}
		inWeek := !a.AnsweredAt.Before(start)
		switch {
		case !a.Correct:
			missed[a.ItemKey] = true
			if inWeek {
				delete(candidate, a.ItemKey)
			}
		case inWeek && missed[a.ItemKey] && !a.PreviousAt.IsZero():
			if gap := a.AnsweredAt.Sub(a.PreviousAt); gap >= comebackGap && gap > candidate[a.ItemKey] {
				candidate[a.ItemKey] = gap
			}
		}
	}
	best, longest := "", time.Duration(0)
	for key, gap := range candidate {
		if gap > longest || (gap == longest && key < best) {
			best, longest = key, gap
		}
	}
	return best
}

func (h *Handler) recentWeeks(ctx context.Context, userID int64, now time.Time, count int) ([]weekView, error) {
	mondays := make([]time.Time, count)
	for i := range mondays {
		mondays[i] = domain.WeekStart(now).AddDate(0, 0, -7*i)
	}
	answers, err := h.scheduler.AnswersSince(ctx, userID, mondays[count-1])
	if err != nil {
		return nil, fmt.Errorf("load answers by week: %w", err)
	}
	days, learnedAt, err := h.weekInputs(ctx, userID)
	if err != nil {
		return nil, err
	}
	return summarizeWeeks(mondays, days, answers, learnedAt), nil
}

func (h *Handler) weekInputs(ctx context.Context, userID int64) ([]string, map[string]time.Time, error) {
	days, err := h.scheduler.ActivityDays(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	learnedAt, err := h.scheduler.LearnedAt(ctx, userID, h.words.Kind)
	if err != nil {
		return nil, nil, fmt.Errorf("load when words were learned: %w", err)
	}
	return days, learnedAt, nil
}

func (h *Handler) weeklyRecap(ctx context.Context, userID int64, now time.Time) *weeklyRecapView {
	if h.scheduler == nil || domain.DaysIntoWeek(now) >= recapDays {
		return nil
	}
	end := domain.WeekStart(now)
	start := end.AddDate(0, 0, -7)
	answers, err := h.scheduler.AnswersSince(ctx, userID, start.Add(-comebackLookback))
	if err != nil {
		slog.WarnContext(ctx, "failed to load last week's answers", "error", err)
		return nil
	}
	days, learnedAt, err := h.weekInputs(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load last week's progress", "error", err)
		return nil
	}
	week := summarizeWeeks([]time.Time{start}, days, answers, learnedAt)[0]
	if week.Days == 0 {
		return nil
	}
	v := &weeklyRecapView{Week: week, Milestones: h.milestonesBetween(ctx, userID, start, end)}
	if key := comebackWord(answers, h.words.Kind, start, end); key != "" {
		v.Comeback = h.reviewLabel(h.words.Kind, key)
	}
	return v
}

func (h *Handler) milestonesBetween(ctx context.Context, userID int64, start, end time.Time) []milestoneView {
	if h.milestones == nil {
		return nil
	}
	stored, err := h.milestones.Milestones(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load milestones", "error", err)
		return nil
	}
	var courses map[int64]course.Course
	var out []milestoneView
	for id, at := range stored {
		if at.Before(start) || !at.Before(end) {
			continue
		}
		if courses == nil {
			courses = h.courseMap(ctx, userID)
		}
		if m, ok := h.describeMilestone(id, at, courses); ok {
			out = append(out, m)
		}
	}
	sortMilestones(out)
	return out
}
