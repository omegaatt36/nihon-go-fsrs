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

// Schedule is the part of the practice scheduler a report reads.
type Schedule interface {
	WordReader
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
	Streak(ctx context.Context, userID int64, now time.Time) (int, error)
	DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, bool, error)
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]study.AnswerRecord, error)
	DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error)
	MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error)
}

// Describer turns a progress key back into the text the learner sees;
// practice.Digester is one.
type Describer interface {
	Describe(kind study.ItemKind, key string) (text, meaning string, ok bool)
}

// Reporter builds read-only progress reports for one learner.
type Reporter struct {
	schedule  Schedule
	textbooks *Textbooks
	words     CourseWords
	describer Describer
}

// ReporterParams is what a Reporter reads from.
type ReporterParams struct {
	Schedule Schedule
	// Textbooks and Words are needed together; nil Textbooks means the learner
	// has none.
	Textbooks *Textbooks
	Words     CourseWords
	// Describer is optional; without it word keys show as their written form
	// and reading.
	Describer Describer
}

// NewReporter builds a Reporter.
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

// Today is the learner's work for one local day.
type Today struct {
	// Day is the learner-local date, YYYY-MM-DD.
	Day string
	// Due counts the due drill items by kind; kinds with none are left out.
	Due       map[study.ItemKind]int
	TotalDue  int
	ShadowDue int
	Streak    int
	// Answered and Correct count today's answers, spoken ones included.
	Answered int
	Correct  int
	// NewLimit is how many new items a day may bring in, ExtraToday how many
	// more the learner asked for today, and Introduced how many today already
	// brought in.
	NewLimit   int
	ExtraToday int
	Introduced int
}

// Today reports the day of now in now's location.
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

// Position is where the learner is in the textbook series they focus on.
type Position struct {
	Series  string
	Volume  int
	Volumes int
	// Course is the title of the volume the learner is in.
	Course      string
	Lesson      int
	LessonTitle string
	Lessons     int
	// LessonWords splits the words of the current lesson.
	LessonWords WordCounts
	// SeriesWords splits every word of the series, as the home page counts it.
	SeriesWords WordCounts
	// FirstUnmet is the earliest reached lesson with a word not yet met; nil
	// once every reached word is met.
	FirstUnmet *LessonRef
}

// WordCounts splits a set of words by how far the learner has got.
type WordCounts struct {
	Total    int
	Learned  int
	Learning int
	Unseen   int
}

// LessonRef names one lesson of a series.
type LessonRef struct {
	Course string
	Volume int
	Lesson int
	Title  string
	// Unmet counts the lesson's words the learner has not met.
	Unmet int
}

// Position reports the learner's place in their focused textbook series; ok
// is false when they have no textbook or focus on a word list.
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

// Item is one practiced item with its lifetime answer totals.
type Item struct {
	Kind    study.ItemKind
	Text    string
	Meaning string
	Correct int
	Wrong   int
}

// Weak lists the items of kind the learner has missed most, at most limit.
// Directions of one item are merged.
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

// describe falls back to a word key's written form and reading, joined as
// the app shows them, when no catalog knows the key: a textbook word, say.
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

// History reports the answers of the last days learner-local days ending
// with now's, oldest first.
func (r *Reporter) History(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	history, err := r.schedule.DailyAnswers(ctx, userID, now, days)
	if err != nil {
		return nil, fmt.Errorf("load answer history: %w", err)
	}
	return history, nil
}
