// Package progress reports where a learner stands: today's work, the lesson reached in
// their course, the words known and the items they keep missing. It only reads, and
// knows no study language, screen or store.
package progress

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Schedule is what a Reporter reads. An app's store has most of it as study contracts;
// study.Scheduler counts due cards and daily answers.
type Schedule interface {
	WordReader
	study.AnswerHistory
	// DueCounts leaves out cards the app can no longer ask.
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
	Streak(ctx context.Context, userID int64, now time.Time) (int, error)
	DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, error)
	DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error)
	MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error)
}

// Describer turns an item key into words a learner can read.
type Describer interface {
	Describe(kind study.ItemKind, key string) (text, meaning string, ok bool)
}

// Reporter builds the reports. It is safe for concurrent use when its Schedule is.
type Reporter struct {
	schedule  Schedule
	textbooks *Textbooks
	words     CourseWords
	describer Describer
	selfRated map[study.ItemKind]bool
}

type ReporterParams struct {
	Schedule Schedule
	// Textbooks is optional. With it, Words.Key is required.
	Textbooks *Textbooks
	Words     CourseWords
	// Describer is optional: without it, a report shows an item's key.
	Describer Describer
	// SelfRated are the kinds counted apart from the drills due, as in study.Policy.
	SelfRated map[study.ItemKind]bool
}

func NewReporter(p ReporterParams) (*Reporter, error) {
	if p.Schedule == nil {
		return nil, fmt.Errorf("progress reporter needs a schedule")
	}
	if p.Textbooks == nil {
		p.Textbooks = NewTextbooks(nil, nil)
	} else if p.Words.Key == nil {
		return nil, fmt.Errorf("progress reporter needs the key of a textbook's words")
	}
	return &Reporter{schedule: p.Schedule, textbooks: p.Textbooks, words: p.Words, describer: p.Describer, selfRated: p.SelfRated}, nil
}

// Today is a learner's day so far.
type Today struct {
	Day string
	// Due and TotalDue leave out the self-rated kinds, which are in SelfRatedDue.
	Due          map[study.ItemKind]int
	TotalDue     int
	SelfRatedDue map[study.ItemKind]int
	Streak       int
	Answered     int
	Correct      int
	NewLimit     int
	ExtraToday   int
	Introduced   int
}

// Today reports the day now falls on, in now's location.
func (r *Reporter) Today(ctx context.Context, userID int64, now time.Time) (Today, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	t := Today{Day: midnight.Format(time.DateOnly), Due: map[study.ItemKind]int{}, SelfRatedDue: map[study.ItemKind]int{}}
	counts, err := r.schedule.DueCounts(ctx, userID, now)
	if err != nil {
		return Today{}, fmt.Errorf("load due counts: %w", err)
	}
	for kind, n := range counts {
		switch {
		case n <= 0:
		case r.selfRated[kind]:
			t.SelfRatedDue[kind] = n
		default:
			t.Due[kind] = n
			t.TotalDue += n
		}
	}
	if t.Streak, err = r.schedule.Streak(ctx, userID, now); err != nil {
		return Today{}, fmt.Errorf("load streak: %w", err)
	}
	answers, err := r.schedule.AnswersSince(ctx, userID, midnight)
	if err != nil {
		return Today{}, fmt.Errorf("load today's answers: %w", err)
	}
	for _, a := range answers {
		t.Answered++
		if a.Correct {
			t.Correct++
		}
	}
	plan, err := r.schedule.DailyPlan(ctx, userID, now)
	if err != nil {
		return Today{}, fmt.Errorf("load daily plan: %w", err)
	}
	t.NewLimit, t.ExtraToday, t.Introduced = plan.NewLimit, plan.ExtraToday, plan.Introduced
	return t, nil
}

// Position is where a learner is in the series they study.
type Position struct {
	Series      string
	Volume      int
	Volumes     int
	Course      string
	Lesson      int
	LessonTitle string
	Lessons     int
	LessonWords WordCounts
	SeriesWords WordCounts
	// FirstUnmet is nil when the learner met every word up to the lesson reached.
	FirstUnmet *LessonRef
}

type WordCounts struct {
	Total    int
	Learned  int
	Learning int
	Unseen   int
}

// LessonRef points at a lesson and says how many of its words are still unmet.
type LessonRef struct {
	Course string
	Volume int
	Lesson int
	Title  string
	Unmet  int
}

// Position returns ok=false for a learner without a course in focus.
func (r *Reporter) Position(ctx context.Context, userID int64) (Position, bool, error) {
	series, ok, err := r.textbooks.FocusedSeries(ctx, userID)
	if err != nil || !ok {
		return Position{}, false, err
	}
	words, err := LoadWords(ctx, r.schedule, userID, r.words.Kind)
	if err != nil {
		return Position{}, false, err
	}
	c := series.Current()
	lesson := c.Reached()
	_, volume := course.SeriesOf(c)
	p := Position{
		Series: series.Name, Volume: volume, Volumes: len(series.Volumes),
		Course: c.Title, Lesson: lesson.Number, LessonTitle: lesson.Title, Lessons: len(c.Lessons),
		LessonWords: countWords(words, c.Keys(lesson.Number, true, r.words.Key)),
		SeriesWords: countWords(words, series.AllKeys(r.words.Key)),
	}
	if uc, ul, unmet, ok := series.FirstUnmet(r.words.Key, words.Met); ok {
		_, v := course.SeriesOf(uc)
		p.FirstUnmet = &LessonRef{Course: uc.Title, Volume: v, Lesson: ul.Number, Title: ul.Title, Unmet: unmet}
	}
	return p, true, nil
}

func countWords(w Words, keys []string) WordCounts {
	learned, learning, unseen := w.Count(keys)
	return WordCounts{Total: len(keys), Learned: learned, Learning: learning, Unseen: unseen}
}

// Item is one item with its lifetime answers, all directions added up.
type Item struct {
	Kind    study.ItemKind
	Text    string
	Meaning string
	Correct int
	Wrong   int
}

// Weak returns the items of kind missed most, the worst first.
func (r *Reporter) Weak(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]Item, error) {
	rows, err := r.schedule.MostMissed(ctx, userID, kind, limit)
	if err != nil {
		return nil, fmt.Errorf("load most missed %s: %w", kind, err)
	}
	index := map[string]int{}
	var items []Item
	for _, p := range rows {
		if i, ok := index[p.ItemKey]; ok {
			items[i].Correct += p.Correct
			items[i].Wrong += p.Wrong
			continue
		}
		text, meaning := r.describe(p.ItemKind, p.ItemKey)
		index[p.ItemKey] = len(items)
		items = append(items, Item{Kind: p.ItemKind, Text: text, Meaning: meaning, Correct: p.Correct, Wrong: p.Wrong})
	}
	return items, nil
}

func (r *Reporter) describe(kind study.ItemKind, key string) (text, meaning string) {
	if r.describer != nil {
		if text, meaning, ok := r.describer.Describe(kind, key); ok {
			return text, meaning
		}
	}
	return key, ""
}

// History counts the answers of each of the last days, the oldest first.
func (r *Reporter) History(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	history, err := r.schedule.DailyAnswers(ctx, userID, now, days)
	if err != nil {
		return nil, fmt.Errorf("load answer history: %w", err)
	}
	return history, nil
}
