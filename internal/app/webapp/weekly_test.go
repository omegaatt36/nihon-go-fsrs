package webapp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestSummarizeWeeksCountsEachWeekOnItsOwn(t *testing.T) {
	loc := time.FixedZone("Asia/Taipei", 8*60*60)
	this := time.Date(2026, 3, 9, 0, 0, 0, 0, loc)
	last := this.AddDate(0, 0, -7)
	at := func(day, hour int) time.Time { return last.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour) }
	answers := []study.AnswerRecord{
		{ItemKind: domain.ItemVocab, ItemKey: "本", AnsweredAt: at(0, 9), IsNew: true, Correct: true},
		{ItemKind: domain.ItemVocab, ItemKey: "本", Direction: "reading_to_meaning", AnsweredAt: at(0, 10), IsNew: true, Correct: true},
		{ItemKind: domain.ItemVocab, ItemKey: "本", AnsweredAt: at(3, 9), PreviousAt: at(0, 9), Correct: true},
		{ItemKind: domain.ItemKana, ItemKey: "あ", AnsweredAt: at(3, 10), PreviousAt: at(1, 9), Correct: false},
		{ItemKind: domain.ItemShadow, ItemKey: "s", AnsweredAt: at(4, 9), IsNew: true, Correct: true},
		{ItemKind: domain.ItemVocab, ItemKey: "水", AnsweredAt: at(8, 9), IsNew: true, Correct: true},
	}
	days := []string{"2026-03-02", "2026-03-05", "2026-03-09"}
	learnedAt := map[string]time.Time{"本": at(3, 9), "水": at(8, 9), "古い": last.AddDate(0, 0, -30)}

	got := summarizeWeeks([]time.Time{this, last}, days, answers, learnedAt)
	want := []weekView{
		{Start: "2026-03-09", Days: 1, Met: 1, Learned: 1},
		{Start: "2026-03-02", Days: 2, Met: 1, Learned: 1, Reviews: 2, Recalled: 1},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("summarizeWeeks = %+v, want %+v", got, want)
	}
}

func TestComebackWordIsTheLongestWaitAfterAMiss(t *testing.T) {
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	day := func(d int) time.Time { return start.AddDate(0, 0, d) }
	vocab := func(key string, at, previous time.Time, correct bool) study.AnswerRecord {
		return study.AnswerRecord{ItemKind: domain.ItemVocab, ItemKey: key, AnsweredAt: at, PreviousAt: previous, Correct: correct}
	}
	answers := []study.AnswerRecord{
		vocab("本", day(-20), time.Time{}, false),
		vocab("本", day(2), day(-10), true),
		vocab("水", day(-9), time.Time{}, false),
		vocab("水", day(1), day(-15), true),
		vocab("水", day(3), day(1), false),
		vocab("花", day(1), day(-30), true),
		vocab("車", day(-3), time.Time{}, false),
		vocab("車", day(1), day(0), true),
	}
	if got := comebackWord(answers, domain.ItemVocab, start, end); got != "本" {
		t.Errorf("comebackWord = %q, want 本: 水 was missed again, 花 was never missed and 車 waited a day", got)
	}
	if got := comebackWord(answers[:1], domain.ItemVocab, start, end); got != "" {
		t.Errorf("comebackWord without a right review = %q, want none", got)
	}
}

func TestHomeShowsLastWeekRecapInTheFirstDaysOfAWeek(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := t.Context()
	now := learnerNow(t)
	monday := domain.WeekStart(now)
	lastWeek := monday.AddDate(0, 0, -5)
	if err := store.RecordActivityDay(ctx, 0, lastWeek); err != nil {
		t.Fatal(err)
	}
	next := study.Progress{ItemKind: domain.ItemVocab, ItemKey: "本\tほん", Direction: "kanji_to_reading", State: fsrs.Review, LastSeen: lastWeek, DueAt: lastWeek.Add(72 * time.Hour), Correct: 1}
	if err := store.RecordAnswerOnce(ctx, study.Progress{}, next, true, study.InputChoice, true, "", ""); err != nil {
		t.Fatal(err)
	}

	recap := h.weeklyRecap(ctx, 0, monday.Add(10*time.Hour))
	if recap == nil || recap.Week.Days != 1 || recap.Week.Met != 1 || recap.Week.Learned != 1 {
		t.Fatalf("Monday recap = %+v, want one day, one new word and one mastered", recap)
	}
	if data, err := json.Marshal(recap); err != nil || strings.Contains(string(data), "Milestones") {
		t.Errorf("recap without milestones = %s, %v, want the field left out", data, err)
	}
	if got := h.weeklyRecap(ctx, 0, monday.AddDate(0, 0, recapDays).Add(10*time.Hour)); got != nil {
		t.Errorf("Thursday recap = %+v, want none", got)
	}
	if got := h.weeklyRecap(ctx, 0, monday.AddDate(0, 0, -7).Add(10*time.Hour)); got != nil {
		t.Errorf("recap of a week without practice = %+v, want none", got)
	}
}
