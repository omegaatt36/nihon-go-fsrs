package webapp

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type untestedItems struct {
	items []roundItem
	today int
}

func (u untestedItems) forToday() []roundItem {
	return u.items[:min(u.today, len(u.items))]
}

func (u untestedItems) addTo(days []study.ForecastDay) {
	left, room := len(u.items), u.today
	for i := range days {
		n := min(left, room)
		days[i].DueCount += n
		left -= n
		room = learner.UntestedPerDay
	}
}

type passedLesson struct {
	course course.Course
	number int
	at     time.Time
}

func (h *Handler) passedLessons(ctx context.Context, userID int64, courses []course.Course) ([]passedLesson, error) {
	var passed []passedLesson
	for _, c := range courses {
		checks, err := h.lessonChecks.LessonChecks(ctx, userID, c.ID)
		if err != nil {
			return nil, fmt.Errorf("load lesson checks: %w", err)
		}
		for _, l := range c.Lessons {
			if check := checks[l.Number]; check.Passed() {
				passed = append(passed, passedLesson{c, l.Number, check.PassedAt})
			}
		}
	}
	return passed, nil
}

func (h *Handler) passedWords(ctx context.Context, userID int64, s course.Series) map[string]bool {
	if h.lessonChecks == nil {
		return nil
	}
	passed, err := h.passedLessons(ctx, userID, s.Volumes)
	if err != nil {
		slog.WarnContext(ctx, "failed to load the passed lessons of a series", "error", err)
		return nil
	}
	words := map[string]bool{}
	for _, l := range passed {
		for _, key := range l.course.Keys(l.number, true, h.words.Key) {
			words[key] = true
		}
	}
	return words
}

func (h *Handler) untestedItems(ctx context.Context, userID int64, now time.Time) (untestedItems, error) {
	if h.lessonChecks == nil || h.courses == nil || h.scheduler == nil {
		return untestedItems{}, nil
	}
	plan, _, err := h.scheduler.DailyPlan(ctx, userID, now)
	if err != nil {
		return untestedItems{}, fmt.Errorf("load daily plan: %w", err)
	}
	if plan.LimitToday() == 0 {
		return untestedItems{}, nil
	}
	courses, err := h.loadCourses(ctx, userID)
	if err != nil {
		return untestedItems{}, fmt.Errorf("load courses: %w", err)
	}
	passed, err := h.passedLessons(ctx, userID, courses)
	if err != nil || len(passed) == 0 {
		return untestedItems{}, err
	}
	started, err := h.startedToday(ctx, userID, inPlanZone(plan, now))
	if err != nil {
		return untestedItems{}, err
	}
	var turns []untestedTurn
	today := learner.UntestedPerDay
	for _, p := range h.itemsOf(passed) {
		keys, err := h.neverAsked(ctx, userID, courses, p, now)
		if err != nil {
			return untestedItems{}, err
		}
		done, err := started(p)
		if err != nil {
			return untestedItems{}, err
		}
		today -= done
		for i, key := range keys {
			turns = append(turns, untestedTurn{roundItem{p.kind, key}, done + i})
		}
	}
	slices.SortStableFunc(turns, func(a, b untestedTurn) int { return cmp.Compare(a.turn, b.turn) })
	u := untestedItems{today: max(today, 0)}
	for _, t := range turns {
		u.items = append(u.items, t.item)
	}
	return u, nil
}

type untestedTurn struct {
	item roundItem
	turn int
}

func (h *Handler) untestedInLesson(ctx context.Context, userID int64, c course.Course, lesson int, now time.Time) int {
	untested, err := h.untestedItems(ctx, userID, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to count what a lesson check left out", "error", err)
		return 0
	}
	count := 0
	for _, p := range h.itemsOf([]passedLesson{{course: c, number: lesson}}) {
		for _, item := range untested.items {
			if _, ok := p.at[item.key]; ok && item.kind == p.kind {
				count++
			}
		}
	}
	return count
}

type passedItems struct {
	kind study.ItemKind
	keys []string
	at   map[string]time.Time
}

func (h *Handler) itemsOf(passed []passedLesson) []passedItems {
	var out []passedItems
	collect := func(kind study.ItemKind, keysOf func(course.Course, int) []string) {
		if _, offered := h.drill(kind); !offered {
			return
		}
		p := passedItems{kind: kind, at: map[string]time.Time{}}
		for _, l := range passed {
			for _, key := range keysOf(l.course, l.number) {
				at, seen := p.at[key]
				if !seen {
					p.keys = append(p.keys, key)
				}
				if !seen || l.at.Before(at) {
					p.at[key] = l.at
				}
			}
		}
		out = append(out, p)
	}
	collect(h.words.Kind, func(c course.Course, lesson int) []string { return c.Keys(lesson, true, h.words.Key) })
	for _, d := range h.lessonDrills {
		if !d.Lesson.Optional {
			collect(d.Kind, func(c course.Course, lesson int) []string { return d.Lesson.Keys(c)(lesson) })
		}
	}
	collect(drill.KindSentence, func(c course.Course, lesson int) []string {
		var keys []string
		for _, s := range c.Sentences(lesson, true) {
			keys = append(keys, s.ItemKey())
		}
		return keys
	})
	return out
}

func (h *Handler) neverAsked(ctx context.Context, userID int64, courses []course.Course, p passedItems, now time.Time) ([]string, error) {
	asked, err := h.scheduler.RetrievabilityFor(ctx, userID, p.kind, now)
	if err != nil {
		return nil, fmt.Errorf("load asked %s items: %w", p.kind, err)
	}
	askable := h.untestedAskable(ctx, userID, p.kind, courses)
	return slices.DeleteFunc(slices.Clone(p.keys), func(key string) bool {
		_, met := asked[key]
		return met || !askable(key)
	}), nil
}

func (h *Handler) untestedAskable(ctx context.Context, userID int64, kind study.ItemKind, courses []course.Course) func(key string) bool {
	askable := func(string) bool { return true }
	if kind == h.words.Kind {
		askable = h.checkableWords(ctx, userID)
	}
	switch kind {
	case drill.KindSentence:
		pool := learnerSentences{courses: courses}.textbook()
		return enoughOptions(pool, askable, func(s course.Sentence) int64 { return s.Course }, drill.CanAskSentence)
	case drill.KindLessonWord:
		pool := learnerWords{courses: courses}.all()
		return enoughOptions(pool, askable, func(w course.Word) int64 { return w.Course }, drill.CanAskLessonWord)
	}
	return askable
}

func enoughOptions[T drill.Item](pool []T, askable func(key string) bool, courseOf func(T) int64, enough func(item T, book []T) bool) func(key string) bool {
	asked, books := make(map[string]T, len(pool)), map[int64][]T{}
	for _, item := range pool {
		if _, seen := asked[item.ItemKey()]; !seen {
			asked[item.ItemKey()] = item
		}
		books[courseOf(item)] = append(books[courseOf(item)], item)
	}
	return func(key string) bool {
		item, ok := asked[key]
		return ok && askable(key) && enough(item, books[courseOf(item)])
	}
}

func (h *Handler) startedToday(ctx context.Context, userID int64, now time.Time) (func(passedItems) (int, error), error) {
	answers, err := h.scheduler.AnswersSince(ctx, userID, time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()))
	if err != nil {
		return nil, fmt.Errorf("load today's answers: %w", err)
	}
	return func(p passedItems) (int, error) {
		directions := map[string]int{}
		for _, a := range answers {
			if at, ok := p.at[a.ItemKey]; ok && a.ItemKind == p.kind && a.IsNew && a.AnsweredAt.After(at) {
				directions[a.ItemKey]++
			}
		}
		if len(directions) == 0 {
			return 0, nil
		}
		planned, err := h.scheduler.IntroducedToday(ctx, userID, p.kind, now)
		if err != nil {
			return 0, fmt.Errorf("load today's new %s items: %w", p.kind, err)
		}
		started := 0
		for key, fresh := range directions {
			if _, ok := planned[key]; ok {
				continue
			}
			cards, err := h.scheduler.ItemProgress(ctx, userID, p.kind, key)
			if err != nil {
				return 0, fmt.Errorf("load a %s item: %w", p.kind, err)
			}
			if len(cards) <= fresh {
				started++
			}
		}
		return started, nil
	}, nil
}

func (h *Handler) nextUntested(ctx context.Context, userID int64, now time.Time, only []study.ItemKind, excluded []practice.DueItem) (practice.DueItem, bool, error) {
	untested, err := h.untestedItems(ctx, userID, now)
	if err != nil {
		return practice.DueItem{}, false, err
	}
	for _, item := range untested.forToday() {
		if len(only) > 0 && !slices.Contains(only, item.kind) {
			continue
		}
		if slices.ContainsFunc(excluded, func(d practice.DueItem) bool { return d.Kind == item.kind && d.ItemKey == item.key }) {
			continue
		}
		due := practice.DueItem{Kind: item.kind, ItemKey: item.key}
		if d, _ := h.drill(item.kind); d.CheckAs != nil {
			due.Direction = d.CheckAs(ctx, userID, item.key)
		}
		return due, true, nil
	}
	return practice.DueItem{}, false, nil
}
