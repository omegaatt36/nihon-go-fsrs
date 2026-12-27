package progress

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type Schedule interface {
	WordReader
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
	Streak(ctx context.Context, userID int64, now time.Time) (int, error)
	DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, bool, error)
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]study.AnswerRecord, error)
	DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error)
	MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error)
}

type Describer interface {
	Describe(kind study.ItemKind, key string) (text, meaning string, ok bool)
}

type Reporter struct {
	schedule  Schedule
	textbooks *Textbooks
	words     CourseWords
	describer Describer
}

type ReporterParams struct {
	Schedule  Schedule
	Textbooks *Textbooks
	Words     CourseWords
	Describer Describer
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
	return &Reporter{schedule: p.Schedule, textbooks: p.Textbooks, words: p.Words, describer: p.Describer}, nil
}

type Today struct {
	Day        string
	Due        map[study.ItemKind]int
	TotalDue   int
	ShadowDue  int
	Streak     int
	Answered   int
	Correct    int
	NewLimit   int
	ExtraToday int
	Introduced int
}

func (r *Reporter) Today(ctx context.Context, userID int64, now time.Time) (Today, error) {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	t := Today{Day: midnight.Format(time.DateOnly), Due: map[study.ItemKind]int{}}
	counts, err := r.schedule.DueCounts(ctx, userID, now)
	if err != nil {
		return Today{}, fmt.Errorf("load due counts: %w", err)
	}
	for kind, n := range counts {
		if n > 0 && kind != domain.ItemShadow {
			t.Due[kind] = n
		}
	}
	t.TotalDue = domain.DrillDue(counts)
	t.ShadowDue = counts[domain.ItemShadow]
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
	plan, ok, err := r.schedule.DailyPlan(ctx, userID, now)
	if err != nil {
		return Today{}, fmt.Errorf("load daily plan: %w", err)
	}
	if ok {
		t.NewLimit, t.ExtraToday, t.Introduced = plan.NewLimit, plan.ExtraToday, plan.Introduced
	}
	return t, nil
}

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
	FirstUnmet  *LessonRef
}

type WordCounts struct {
	Total    int
	Learned  int
	Learning int
	Unseen   int
}

type LessonRef struct {
	Course string
	Volume int
	Lesson int
	Title  string
	Unmet  int
}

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

type Item struct {
	Kind    study.ItemKind
	Text    string
	Meaning string
	Correct int
	Wrong   int
}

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
	written, reading, ok := strings.Cut(key, "\t")
	if !ok || written == reading || reading == "" {
		return written, ""
	}
	return written + "（" + reading + "）", ""
}

func (r *Reporter) History(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	history, err := r.schedule.DailyAnswers(ctx, userID, now, days)
	if err != nil {
		return nil, fmt.Errorf("load answer history: %w", err)
	}
	return history, nil
}
