package webapp

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// learnerNow is the time for a learner who never picked a time zone, which is
// not always the zone the test runs in.
func learnerNow(t *testing.T) time.Time {
	t.Helper()
	zone, err := domain.ParseTimezone(domain.DefaultTimezone())
	if err != nil {
		t.Fatal(err)
	}
	return time.Now().In(zone)
}

// Seeds every day of the two weeks before this one, with two days off in the
// second, and today: the earlier weeks count as two, and this week is open.
func TestHomeShowsWeekStreakAfterActivity(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := learnerNow(t)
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

// One of the two zones is always on another date than the server, whatever
// zone and hour the test runs in.
func TestPracticeCountsOnTheLearnersCalendar(t *testing.T) {
	for _, zone := range []string{"Pacific/Kiritimati", "Pacific/Pago_Pago"} {
		t.Run(zone, func(t *testing.T) {
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatal(err)
			}
			h, store := newTestHandlerWithStore(t)
			if err := store.SaveDailyPlan(t.Context(), 0, study.DailyPlan{NewLimit: 5, Timezone: zone}); err != nil {
				t.Fatal(err)
			}
			// Midnight may pass while the test runs.
			before := time.Now().In(loc).Format(time.DateOnly)
			answerKana(t, h, false)
			home := getHome(t, h)
			stats := decodeEnvelope[statsView](t, serve(t, h.handleStats, "/ui/stats", nil)).Data
			after := time.Now().In(loc).Format(time.DateOnly)

			days, err := store.ActivityDays(t.Context(), 0)
			if err != nil || len(days) != 1 || !slices.Contains([]string{before, after}, days[0]) {
				t.Fatalf("activity days = %v (err %v), want the learner's date %s", days, err, before)
			}
			if before != after {
				return
			}
			if home.Streak.DaysThisWeek != 1 {
				t.Errorf("home counts %d practice days this week, want 1", home.Streak.DaysThisWeek)
			}
			if len(stats.Weeks) == 0 || stats.Weeks[0].Days != 1 {
				t.Errorf("stats weeks = %+v, want one practice day this week", stats.Weeks)
			}
			if n := len(stats.Daily); n == 0 || stats.Daily[n-1].Date != before || stats.Daily[n-1].Total != 1 {
				t.Errorf("daily answers = %+v, want one on %s", stats.Daily, before)
			}
		})
	}
}
