package webapp

import (
	"context"
	"testing"
	"time"
)

// Seeds every day of the two weeks before this one, with two days off in the
// second, and today: the earlier weeks count as two, and this week is open.
func TestHomeShowsWeekStreakAfterActivity(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	days := []time.Time{today}
	for i := 1; i <= 14; i++ {
		if i != 2 && i != 5 {
			days = append(days, monday.AddDate(0, 0, -i))
		}
	}
	for _, day := range days {
		if err := store.RecordActivityDay(context.Background(), 0, day); err != nil {
			t.Fatalf("seed activity day %s: %v", day.Format(time.DateOnly), err)
		}
	}
	got := getHome(t, h).Streak
	if !got.Show || got.DaysThisWeek != 1 || got.WeekGoal != 5 || got.Weeks != 2 {
		t.Errorf("streak = %+v, want 1 day this week and 2 weeks", got)
	}
}

// An empty history shows a real 0 from a configured database.
func TestHomeShowsZeroStreakWithoutActivity(t *testing.T) {
	if got := getHome(t, newTestHandlerWithDB(t)).Streak; !got.Show || got.DaysThisWeek != 0 || got.Weeks != 0 {
		t.Errorf("streak = %+v, want a shown 0", got)
	}
}

// Without a database the streak figure is omitted entirely, like the due and
// coverage figures — a zero from "no data source" would look like a real 0.
func TestHomeOmitsStreakWithoutDB(t *testing.T) {
	if got := getHome(t, newTestHandler(t)).Streak; got.Show {
		t.Errorf("streak = %+v, want it hidden without a scheduler", got)
	}
}
