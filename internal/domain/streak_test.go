package domain

import (
	"testing"
	"time"
)

func streakNow(t *testing.T) time.Time {
	t.Helper()
	loc := time.FixedZone("JST", 9*3600)
	return time.Date(2026, 8, 29, 10, 0, 0, 0, loc)
}

func TestStreak(t *testing.T) {
	tests := []struct {
		name string
		days []string
		now  time.Time
		want int
	}{
		{name: "active today only", days: []string{"2026-08-29"}, want: 1},
		{name: "active yesterday only", days: []string{"2026-08-28"}, want: 1},
		{name: "today plus earlier consecutive run", days: []string{"2026-08-25", "2026-08-26", "2026-08-27", "2026-08-28", "2026-08-29"}, want: 5},
		{name: "yesterday plus earlier run, today inactive", days: []string{"2026-08-25", "2026-08-26", "2026-08-27", "2026-08-28"}, want: 4},
		{name: "gap two days ago breaks the run", days: []string{"2026-08-20", "2026-08-27", "2026-08-28", "2026-08-29"}, want: 3},
		{name: "last activity three days ago resets to zero", days: []string{"2026-08-25", "2026-08-26"}, want: 0},
		{name: "no activity at all", days: nil, want: 0},
		{name: "single old day", days: []string{"2026-01-15"}, want: 0},
		{name: "month boundary jan 1 over dec 31", days: []string{"2025-12-28", "2025-12-29", "2025-12-30", "2025-12-31", "2026-01-01"}, now: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC), want: 5},
		{name: "year boundary yesterday only", days: []string{"2025-12-31"}, now: time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC), want: 1},
		{name: "leap year feb 29", days: []string{"2028-02-28", "2028-02-29", "2028-03-01"}, now: time.Date(2028, 3, 1, 8, 0, 0, 0, time.UTC), want: 3},
		{name: "today only, same instant elsewhere is calendar-day keyed", days: []string{"2026-08-29"}, now: time.Date(2026, 8, 29, 23, 59, 0, 0, time.UTC), want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := tt.now
			if now.IsZero() {
				now = streakNow(t)
			}
			if got := Streak(tt.days, now); got != tt.want {
				t.Errorf("Streak(%v, %v) = %d, want %d", tt.days, now, got, tt.want)
			}
		})
	}
}

func TestStreakIgnoresMalformedDays(t *testing.T) {
	now := streakNow(t)
	days := []string{"garbage", "2026-08-28", "2026-08-29"}
	if got := Streak(days, now); got != 2 {
		t.Errorf("Streak with malformed entry = %d, want 2", got)
	}
}
