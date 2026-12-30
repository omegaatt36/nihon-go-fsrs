package remindertext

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
	wednesday := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	sunday := time.Date(2026, 8, 30, 9, 0, 0, 0, time.UTC)
	line := fmt.Sprintf(en.Reminder[wednesday.YearDay()%len(en.Reminder)], 3)
	tests := []struct {
		name   string
		drills int
		shadow int
		week   study.WeekStreak
		now    time.Time
		want   string
	}{
		{"no practice this week says nothing about the week", 3, 0, study.WeekStreak{}, wednesday, line},
		{"days so far", 3, 0, study.WeekStreak{DaysThisWeek: 2}, wednesday, line + "\n" + fmt.Sprintf(en.WeekSoFar, 2)},
		{"one day short", 3, 0, study.WeekStreak{DaysThisWeek: 4}, wednesday, line + "\n" + en.WeekOneMore},
		{"one day short on Sunday", 3, 0, study.WeekStreak{DaysThisWeek: 4}, sunday, fmt.Sprintf(en.Reminder[sunday.YearDay()%len(en.Reminder)], 3) + "\n" + fmt.Sprintf(en.WeekSoFar, 4)},
		{"goal reached", 3, 0, study.WeekStreak{DaysThisWeek: 5, Weeks: 1}, wednesday, line + "\n" + fmt.Sprintf(en.WeekReached, 5)},
		{"weeks in a row", 3, 0, study.WeekStreak{DaysThisWeek: 6, Weeks: 3}, wednesday, line + "\n" + fmt.Sprintf(en.WeekRun, 6, 3)},
		{"shadowing only", 0, 4, study.WeekStreak{}, wednesday, fmt.Sprintf(en.ShadowReminder[wednesday.YearDay()%len(en.ShadowReminder)], 4)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := reminderMessage(en, tt.drills, tt.shadow, tt.week, tt.now); got != tt.want {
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
		seen[reminderMessage(en, 1, 0, study.WeekStreak{}, day.AddDate(0, 0, i))] = true
	}
	if len(seen) != len(en.Reminder) {
		t.Errorf("%d days gave %d different messages, want %d", len(en.Reminder), len(seen), len(en.Reminder))
	}
}

func TestReminderCountsOnlyTheDrillsHomeReviews(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	en := texts[domain.LocaleEN]
	tests := []struct {
		name   string
		prefs  prefsStub
		counts map[study.ItemKind]int
		want   string
	}{
		{"drills left out", `{"reviewOff":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemVocab: 5}, reminderMessage(en, 2, 0, study.WeekStreak{}, now)},
		{"nothing due but drills left out", `{"reviewOff":["kana","kanji"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemKanji: 1}, ""},
		{"shadowing counts with drills left out", `{"reviewOff":["kana"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemShadow: 2}, reminderMessage(en, 0, 2, study.WeekStreak{}, now)},
		{"nothing left out wins over an older list", `{"reviewOff":[],"reviewKinds":["kana"]}`, map[study.ItemKind]int{domain.ItemVocab: 5}, reminderMessage(en, 5, 0, study.WeekStreak{}, now)},
		{"chosen drills only", `{"reviewKinds":["kana"]}`, map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemVocab: 5}, reminderMessage(en, 2, 0, study.WeekStreak{}, now)},
		{"nothing due in chosen drills", `{"reviewKinds":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 3}, ""},
		{"shadowing still counts", `{"reviewKinds":["vocab"]}`, map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemShadow: 2}, reminderMessage(en, 0, 2, study.WeekStreak{}, now)},
		{"every original drill means every drill", `{"reviewKinds":["kana","vocab","verb","particle","cloze"]}`, map[study.ItemKind]int{domain.ItemKanji: 4}, reminderMessage(en, 4, 0, study.WeekStreak{}, now)},
		{"shadowing is counted apart", "", map[study.ItemKind]int{domain.ItemKana: 2, domain.ItemShadow: 5}, reminderMessage(en, 2, 5, study.WeekStreak{}, now)},
		{"nothing due", "", map[study.ItemKind]int{domain.ItemKana: 0}, ""},
		{"none saved means every drill", `{"locale":"en"}`, map[study.ItemKind]int{domain.ItemKanji: 1}, reminderMessage(en, 1, 0, study.WeekStreak{}, now)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Writer{Preferences: tt.prefs}.WriteReminder(t.Context(), 1, tt.counts, now)
			if got.Text != tt.want || ok != (tt.want != "") {
				t.Errorf("reminder = %q, %v; want %q", got.Text, ok, tt.want)
			}
		})
	}
}

type streakStub struct {
	week study.WeekStreak
	err  error
}

func (s streakStub) WeekStreak(context.Context, int64, time.Time) (study.WeekStreak, error) {
	return s.week, s.err
}

func TestReminderAddsTheWeek(t *testing.T) {
	now := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)
	en := texts[domain.LocaleEN]
	tests := []struct {
		name   string
		streak streakStub
		want   string
	}{
		{"week reached", streakStub{week: study.WeekStreak{DaysThisWeek: 5, Weeks: 1}}, fmt.Sprintf(en.WeekReached, 5)},
		{"read failure sends without the week", streakStub{err: errors.New("db down")}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			message, _ := Writer{Streak: tt.streak}.WriteReminder(t.Context(), 1, map[study.ItemKind]int{domain.ItemKana: 2}, now)
			got := message.Text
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
