package core_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type flagApp struct {
	cards    map[string]study.Progress
	active   map[time.Time]bool
	met      map[string]bool
	newLimit int
}

var _ study.SchedulerStore = (*flagApp)(nil)

const flagKind study.ItemKind = "flag"

func newFlagApp() *flagApp {
	return &flagApp{cards: map[string]study.Progress{}, active: map[time.Time]bool{}, met: map[string]bool{}, newLimit: 2}
}

func cardID(userID int64, kind study.ItemKind, direction, key string) string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%s", userID, kind, direction, key)
}

func (a *flagApp) Get(_ context.Context, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	p, ok := a.cards[cardID(userID, kind, direction, itemKey)]
	return p, ok, nil
}

func (a *flagApp) Upsert(_ context.Context, p study.Progress) error {
	a.cards[cardID(p.UserID, p.ItemKind, p.Direction, p.ItemKey)] = p
	return nil
}

func (a *flagApp) RecordActivityDay(_ context.Context, _ int64, day time.Time) error {
	a.active[day] = true
	return nil
}

func (a *flagApp) Due(_ context.Context, userID int64, kind study.ItemKind, direction string, now time.Time, limit int) ([]study.Progress, error) {
	var out []study.Progress
	for _, p := range a.cards {
		if p.UserID == userID && p.ItemKind == kind && p.Direction == direction && !p.DueAt.After(now) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(x, y study.Progress) int { return x.DueAt.Compare(y.DueAt) })
	return out[:min(limit, len(out))], nil
}

func (a *flagApp) SeenKeys(_ context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	seen := map[string]struct{}{}
	for _, p := range a.cards {
		if p.UserID == userID && p.ItemKind == kind && p.Direction == direction {
			seen[p.ItemKey] = struct{}{}
		}
	}
	return seen, nil
}

func (a *flagApp) DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]study.Progress, error) {
	return a.Due(ctx, userID, flagKind, "to_country", now, limit)
}

func (a *flagApp) DailyPlan(context.Context, int64, time.Time) (study.DailyPlan, error) {
	return study.DailyPlan{NewLimit: a.newLimit, Timezone: "UTC", Introduced: len(a.met)}, nil
}

func (a *flagApp) IntroduceItem(_ context.Context, _ int64, _ study.ItemKind, itemKey string, _ time.Time) (bool, error) {
	if len(a.met) >= a.newLimit {
		return false, nil
	}
	a.met[itemKey] = true
	return true, nil
}

func (a *flagApp) IntroducedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	keys := map[string]struct{}{}
	for k := range a.met {
		keys[k] = struct{}{}
	}
	return keys, nil
}

func (a *flagApp) answer(t *testing.T, key string, correct bool, now time.Time) study.Progress {
	t.Helper()
	ctx := t.Context()
	prev, ok, err := a.Get(ctx, 1, flagKind, "to_country", key)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		prev = study.Progress{UserID: 1, ItemKind: flagKind, ItemKey: key, Direction: "to_country"}
	}
	next, err := study.Advance(prev, correct, now)
	if err != nil {
		t.Fatalf("Advance: %v", err)
	}
	if err := a.Upsert(ctx, next); err != nil {
		t.Fatal(err)
	}
	if err := a.RecordActivityDay(ctx, 1, now.Truncate(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	return next
}

func TestASecondAppStudiesWithTheCoreAlone(t *testing.T) {
	app := newFlagApp()
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)

	missed := app.answer(t, "blue-white-red", false, start)
	known := app.answer(t, "red-white-red", true, start)
	if missed.Wrong != 1 || known.Correct != 1 {
		t.Fatalf("tallies: missed %+v, known %+v", missed, known)
	}
	if !missed.DueAt.Before(known.DueAt) {
		t.Fatalf("a miss is due at %v, after a right answer at %v", missed.DueAt, known.DueAt)
	}

	if due, _ := app.Due(t.Context(), 1, flagKind, "to_country", start, 10); len(due) != 0 {
		t.Fatalf("cards answered just now are due: %+v", due)
	}
	later := known.DueAt
	due, err := app.Due(t.Context(), 1, flagKind, "to_country", later, 10)
	if err != nil || len(due) != 2 || due[0].ItemKey != "blue-white-red" {
		t.Fatalf("queue at %v = %+v (err %v), want both cards, the missed one first", later, due, err)
	}

	again := app.answer(t, "red-white-red", true, later)
	if !again.DueAt.After(later.Add(known.DueAt.Sub(start))) {
		t.Errorf("second right answer is due %v after the review, want a longer gap than the first %v", again.DueAt.Sub(later), known.DueAt.Sub(start))
	}
	if r := again.Retrievability(later); r < 0.89 {
		t.Errorf("recall probability right after a review = %.2f", r)
	}
	if seen, _ := app.SeenKeys(t.Context(), 1, flagKind, "to_country"); len(seen) != 2 || len(app.active) != 1 {
		t.Errorf("seen %v and %d active days, want both flags on one day", seen, len(app.active))
	}
}

func TestASecondAppSchedulesWithTheCore(t *testing.T) {
	app := newFlagApp()
	scheduler := study.NewScheduler(app, study.Policy{})
	ctx := t.Context()
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	flags := []string{"blue-white-red", "red-white-red", "green-white-red"}

	var asked []string
	for range flags {
		pool := slices.DeleteFunc(slices.Clone(flags), func(k string) bool { return slices.Contains(asked, k) })
		key, err := scheduler.NextKey(ctx, 1, flagKind, "to_country", pool, start)
		if err != nil {
			t.Fatal(err)
		}
		if key == "" {
			break
		}
		asked = append(asked, key)
		if err := scheduler.RecordAnswer(ctx, 1, flagKind, "to_country", key, key != "red-white-red", study.InputChoice, start, study.AnswerAttempt{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(asked) != app.newLimit || len(app.cards) != app.newLimit {
		t.Fatalf("asked %v and met %v, want new flags only up to the daily limit of %d", asked, app.met, app.newLimit)
	}

	later := start.Add(30 * 24 * time.Hour)
	item, ok, err := scheduler.NextDue(ctx, 1, later)
	if err != nil || !ok || item.Kind != flagKind || !app.met[item.ItemKey] {
		t.Fatalf("NextDue = %+v, ok %v, err %v, want a flag the learner met", item, ok, err)
	}
}

func TestASecondAppImportsACourseWithTheCore(t *testing.T) {
	const file = "book,lesson,type,ja,zh\n" +
		"Flags of Europe,1,word,blue-white-red,France\n" +
		"Flags of Europe,1,example,The French flag has three stripes.,Three stripes\n" +
		"Flags of Europe,2,word,red-white-red,Austria\n"
	in, err := course.Parse(strings.NewReader(file), nil)
	if err != nil {
		t.Fatal(err)
	}
	book := course.Build(in, nil)
	keyOf := func(e course.Entry) string { return e.Word }
	if keys, want := book.Keys(2, false, keyOf), []string{"blue-white-red", "red-white-red"}; !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}

	app := newFlagApp()
	app.answer(t, "blue-white-red", true, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	knows := func(key string) bool {
		_, ok := app.cards[cardID(1, flagKind, "to_country", key)]
		return ok
	}
	got := book.CanDo(1, keyOf, knows, func(string) bool { return false })
	if want := (course.LessonCanDo{Sentences: 1, Words: 1, Known: 1}); got != want {
		t.Errorf("CanDo = %+v, want %+v", got, want)
	}
}

func TestASecondAppAsksADrillWithTheCore(t *testing.T) {
	flags := drill.ChoiceDrill{
		Kind: flagKind, Title: "國旗", TitleEN: "Flags", Hint: "這是哪一國的國旗？", HintEN: "Whose flag is this?", Badge: "旗",
		Items: []drill.ChoiceItem{
			{Key: "blue-white-red", Prompt: "blue, white, red", Answer: "France", Wrong: []string{"Austria", "Italy", "Spain"}},
			{Key: "red-white-red", Prompt: "red, white, red", Answer: "Austria", Wrong: []string{"France", "Italy", "Spain"}},
		},
	}
	if err := flags.Validate(); err != nil {
		t.Fatal(err)
	}
	app := newFlagApp()
	scheduler := study.NewScheduler(app, drill.CoursePolicy())
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	i, err := drill.ChoicePicker(t.Context(), scheduler, 1, flagKind, now)(flags.Items)
	if err != nil || i < 0 {
		t.Fatalf("picked %d, %v; want a flag to ask", i, err)
	}
	item := flags.Items[i]
	if options := drill.ChoiceOptions(item); len(options) != drill.OptionCount || !slices.Contains(options, item.Answer) {
		t.Fatalf("options = %v, want %d with %s", options, drill.OptionCount, item.Answer)
	}
	if err := scheduler.RecordAnswer(t.Context(), 1, flagKind, drill.ChoicePick, item.Key, true, study.InputChoice, now, study.AnswerAttempt{}); err != nil {
		t.Fatal(err)
	}
	if p, ok, err := app.Get(t.Context(), 1, flagKind, drill.ChoicePick, item.Key); err != nil || !ok || p.Correct != 1 {
		t.Errorf("progress = %+v, %v, %v; want one right answer to %s", p, ok, err, item.Key)
	}
}

type flagReports struct {
	*flagApp
	scheduler *study.Scheduler
}

func (r flagReports) LearnedKeys(_ context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	learned := map[string]struct{}{}
	for _, p := range r.cards {
		if p.UserID == userID && p.ItemKind == kind && p.InReview() {
			learned[p.ItemKey] = struct{}{}
		}
	}
	return learned, nil
}

func (r flagReports) MarksFor(context.Context, int64) (map[string]string, error) { return nil, nil }

func (r flagReports) AnswersSince(context.Context, int64, time.Time) ([]study.AnswerRecord, error) {
	return nil, nil
}

func (r flagReports) Streak(context.Context, int64, time.Time) (int, error) {
	return len(r.active), nil
}

func (r flagReports) MostMissed(_ context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error) {
	var out []study.Progress
	for _, p := range r.cards {
		if p.UserID == userID && p.ItemKind == kind && p.Wrong > 0 {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(x, y study.Progress) int { return y.Wrong - x.Wrong })
	return out[:min(limit, len(out))], nil
}

func (r flagReports) DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error) {
	return r.scheduler.DueCounts(ctx, userID, now, func(study.DueItem) (bool, error) { return true, nil })
}

func (r flagReports) DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	return r.scheduler.DailyAnswers(ctx, userID, now, days)
}

func TestASecondAppReportsProgressWithTheCore(t *testing.T) {
	app := newFlagApp()
	start := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	app.answer(t, "blue-white-red", false, start)
	reporter, err := progress.NewReporter(progress.ReporterParams{
		Schedule: flagReports{flagApp: app, scheduler: study.NewScheduler(app, study.Policy{})},
	})
	if err != nil {
		t.Fatal(err)
	}
	today, err := reporter.Today(t.Context(), 1, start.Add(time.Hour))
	if err != nil || today.TotalDue != 1 || today.Streak != 1 || today.NewLimit != app.newLimit {
		t.Errorf("Today = %+v, %v; want the missed flag due on the first day", today, err)
	}
	weak, err := reporter.Weak(t.Context(), 1, flagKind, 5)
	if want := []progress.Item{{Kind: flagKind, Text: "blue-white-red", Wrong: 1}}; err != nil || !slices.Equal(weak, want) {
		t.Errorf("Weak = %+v, %v; want %+v", weak, err, want)
	}
}
