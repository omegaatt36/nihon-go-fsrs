package domain

import (
	"testing"
	"time"
)

func TestWeeklyStreakCountsWeeksWithFiveActiveDays(t *testing.T) {
	loc := time.FixedZone("Asia/Taipei", 8*60*60)
	// Wednesday 2026-03-11; its week starts on Monday 2026-03-09.
	now := time.Date(2026, 3, 11, 21, 0, 0, 0, loc)
	fullWeek := func(monday string, skip ...int) []string {
		start, _ := time.ParseInLocation(dateLayout, monday, loc)
		var out []string
		for i := range 7 {
			skipped := false
			for _, s := range skip {
				skipped = skipped || s == i
			}
			if !skipped {
				out = append(out, start.AddDate(0, 0, i).Format(dateLayout))
			}
		}
		return out
	}
	join := func(parts ...[]string) []string {
		var out []string
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}

	for _, tc := range []struct {
		name string
		days []string
		want WeekStreak
	}{
		{"nothing yet", nil, WeekStreak{}},
		{"this week only", []string{"2026-03-09", "2026-03-11"}, WeekStreak{DaysThisWeek: 2}},
		{"two days off last week still count it", join(fullWeek("2026-03-02", 2, 6), []string{"2026-03-10"}), WeekStreak{DaysThisWeek: 1, Weeks: 1}},
		{"three days off end the run", join(fullWeek("2026-02-23"), fullWeek("2026-03-02", 0, 3, 6)), WeekStreak{}},
		{"an earlier gap stops the count", join(fullWeek("2026-02-16"), fullWeek("2026-02-23", 0, 1, 2), fullWeek("2026-03-02")), WeekStreak{Weeks: 1}},
		{"the open week starts counting at five days", join(fullWeek("2026-03-02"), fullWeek("2026-03-09")), WeekStreak{DaysThisWeek: 3, Weeks: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := WeeklyStreak(tc.days, now); got != tc.want {
				t.Errorf("WeeklyStreak = %+v, want %+v", got, tc.want)
			}
		})
	}

	sunday := time.Date(2026, 3, 15, 23, 0, 0, 0, loc)
	if got := WeeklyStreak(fullWeek("2026-03-09", 1, 4), sunday); got != (WeekStreak{DaysThisWeek: 5, Weeks: 1}) {
		t.Errorf("WeeklyStreak on Sunday = %+v, want the week counted at five days", got)
	}
}
