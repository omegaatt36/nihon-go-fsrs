package reminder

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestReminderMessage(t *testing.T) {
	en := texts[domain.LocaleEN]
	// 2026-08-26 is a Wednesday and 2026-08-30 a Sunday.
	wednesday := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	sunday := time.Date(2026, 8, 30, 9, 0, 0, 0, time.UTC)
	line := fmt.Sprintf(en.Reminder[wednesday.YearDay()%len(en.Reminder)], 3)
	tests := []struct {
		name   string
		drills int
		shadow int
		week   domain.WeekStreak
		now    time.Time
		want   string
	}{
		{"no practice this week says nothing about the week", 3, 0, domain.WeekStreak{}, wednesday, line},
		{"days so far", 3, 0, domain.WeekStreak{DaysThisWeek: 2}, wednesday, line + "\n" + fmt.Sprintf(en.WeekSoFar, 2)},
		{"one day short", 3, 0, domain.WeekStreak{DaysThisWeek: 4}, wednesday, line + "\n" + en.WeekOneMore},
		{"one day short on Sunday", 3, 0, domain.WeekStreak{DaysThisWeek: 4}, sunday, fmt.Sprintf(en.Reminder[sunday.YearDay()%len(en.Reminder)], 3) + "\n" + fmt.Sprintf(en.WeekSoFar, 4)},
		{"goal reached", 3, 0, domain.WeekStreak{DaysThisWeek: 5, Weeks: 1}, wednesday, line + "\n" + fmt.Sprintf(en.WeekReached, 5)},
		{"weeks in a row", 3, 0, domain.WeekStreak{DaysThisWeek: 6, Weeks: 3}, wednesday, line + "\n" + fmt.Sprintf(en.WeekRun, 6, 3)},
		{"shadowing only", 0, 4, domain.WeekStreak{}, wednesday, fmt.Sprintf(en.ShadowReminder[wednesday.YearDay()%len(en.ShadowReminder)], 4)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reminderMessage(en, tt.drills, tt.shadow, tt.now, tt.week, tt.now); got != tt.want {
				t.Errorf("reminderMessage = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReminderMessageChangesByDay(t *testing.T) {
	en := texts[domain.LocaleEN]
	day := time.Date(2026, 8, 26, 0, 0, 0, 0, time.UTC)
	seen := map[string]bool{}
	for i := range len(en.Reminder) {
		seen[reminderMessage(en, 1, 0, day.AddDate(0, 0, i), domain.WeekStreak{}, day)] = true
	}
	if len(seen) != len(en.Reminder) {
		t.Errorf("%d days gave %d different messages, want %d", len(en.Reminder), len(seen), len(en.Reminder))
	}
}

type rawPrefsStub map[int64]string

func (p rawPrefsStub) LearnerPreferences(_ context.Context, userID int64) (domain.LearnerPreferences, bool, error) {
	raw, ok := p[userID]
	if !ok {
		return domain.LearnerPreferences{}, false, nil
	}
	return domain.LearnerPreferences{Prefs: []byte(raw)}, true, nil
}

func (rawPrefsStub) SaveLearnerPreferences(context.Context, int64, domain.LearnerPreferences) error {
	return nil
}

func TestRunOnceCountsOnlyTheDrillsHomeReviews(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	en := texts[domain.LocaleEN]
	tests := []struct {
		name   string
		prefs  string
		counts map[study.ItemKind]int
		want   string
	}{
		{"drills left out", `{"reviewOff":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemVocab: 5}, reminderMessage(en, 2, 0, now, domain.WeekStreak{}, now)},
		{"nothing due but drills left out", `{"reviewOff":["kana","kanji"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemKanji: 1}, ""},
		{"shadowing counts with drills left out", `{"reviewOff":["kana"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemShadow: 2}, reminderMessage(en, 0, 2, now, domain.WeekStreak{}, now)},
		{"nothing left out wins over an older list", `{"reviewOff":[],"reviewKinds":["kana"]}`, map[study.ItemKind]int{domain.ItemVocab: 5}, reminderMessage(en, 5, 0, now, domain.WeekStreak{}, now)},
		{"chosen drills only", `{"reviewKinds":["kana"]}`, map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemVocab: 5}, reminderMessage(en, 2, 0, now, domain.WeekStreak{}, now)},
		{"nothing due in chosen drills", `{"reviewKinds":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 3}, ""},
		{"shadowing still counts", `{"reviewKinds":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemShadow: 2}, reminderMessage(en, 0, 2, now, domain.WeekStreak{}, now)},
		{"every original drill means every drill", `{"reviewKinds":["kana","vocab","verb","particle","cloze"]}`, map[study.ItemKind]int{domain.ItemKanji: 4}, reminderMessage(en, 4, 0, now, domain.WeekStreak{}, now)},
		{"none saved means every drill", `{"locale":"en"}`, map[study.ItemKind]int{domain.ItemKanji: 1}, reminderMessage(en, 1, 0, now, domain.WeekStreak{}, now)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: tt.counts}}
			sender := &senderStub{}
			deps := testDeps([]int64{1}, counter, sender, newDedupFake(), now)
			deps.Preferences = rawPrefsStub{1: tt.prefs}
			if err := runOnce(context.Background(), deps, now); err != nil {
				t.Fatalf("runOnce: %v", err)
			}
			if got := sender.sent[1]; got != tt.want {
				t.Errorf("reminder = %q, want %q", got, tt.want)
			}
		})
	}
}

type streakStub struct {
	week domain.WeekStreak
	err  error
}

func (s streakStub) WeekStreak(context.Context, int64, time.Time) (domain.WeekStreak, error) {
	return s.week, s.err
}

func TestRunOnceAddsTheWeek(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	en := texts[domain.LocaleEN]
	tests := []struct {
		name   string
		streak streakStub
		want   string
	}{
		{"week reached", streakStub{week: domain.WeekStreak{DaysThisWeek: 5, Weeks: 1}}, fmt.Sprintf(en.WeekReached, 5)},
		{"read failure sends without the week", streakStub{err: errors.New("db down")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {domain.ItemKana: 2}}}
			sender := &senderStub{}
			deps := testDeps([]int64{1}, counter, sender, newDedupFake(), now)
			deps.Streak = tt.streak
			if err := runOnce(context.Background(), deps, now); err != nil {
				t.Fatalf("runOnce: %v", err)
			}
			got := sender.sent[1]
			if !strings.HasPrefix(got, fmt.Sprintf(en.Reminder[now.YearDay()%len(en.Reminder)], 2)) {
				t.Fatalf("reminder = %q, want the due line first", got)
			}
			if tt.want == "" && strings.Contains(got, "\n") {
				t.Errorf("reminder = %q, want no week line", got)
			}
			if tt.want != "" && !strings.HasSuffix(got, "\n"+tt.want) {
				t.Errorf("reminder = %q, want it to end with %q", got, tt.want)
			}
		})
	}
}

// streakSpy records the time the week was asked for.
type streakSpy struct{ now time.Time }

func (s *streakSpy) WeekStreak(_ context.Context, _ int64, now time.Time) (domain.WeekStreak, error) {
	s.now = now
	return domain.WeekStreak{}, nil
}

// Practice days are kept on the learner's calendar, so the week is too: Monday
// morning in Tokyo is still Sunday where this server runs.
func TestRunOnceCountsTheLearnersWeek(t *testing.T) {
	now := time.Date(2026, 8, 30, 23, 0, 0, 0, time.UTC)
	streak := &streakSpy{}
	counter := &counterStub{counts: map[int64]map[study.ItemKind]int{1: {domain.ItemKana: 2}}}
	deps := testDeps([]int64{1}, counter, &senderStub{}, newDedupFake(), now)
	deps.Settings = &settingsFake{byUser: map[int64]domain.ReminderSettings{1: enabledSettings(8*60, "Asia/Tokyo")}}
	deps.Streak = streak
	if err := runOnce(t.Context(), deps, now); err != nil {
		t.Fatal(err)
	}
	if got := streak.now.Format(time.DateTime); got != "2026-08-31 08:00:00" {
		t.Errorf("week counted at %s, want Monday 08:00 in Tokyo", got)
	}
}
