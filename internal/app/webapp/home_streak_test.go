package webapp

import (
	"context"
	"testing"
	"time"
)

// Seeds yesterday + today relative to the test's clock: the pair stays a
// 2-day streak even if the suite crosses local midnight between seeding and
// rendering, since the shifted window still ends on an active day (the
// handler re-derives "today" from its own time.Now()).
func TestHomeShowsStreakAfterActivity(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, now.Location())
	for _, day := range []time.Time{today, today.AddDate(0, 0, -1)} {
		if err := store.RecordActivityDay(context.Background(), 0, day); err != nil {
			t.Fatalf("seed activity day %s: %v", day.Format(time.DateOnly), err)
		}
	}
	if got := getHome(t, h).Streak; !got.Show || got.Count != 2 {
		t.Errorf("streak = %+v, want a shown 2-day streak", got)
	}
}

// An empty history shows a real 0 from a configured database.
func TestHomeShowsZeroStreakWithoutActivity(t *testing.T) {
	if got := getHome(t, newTestHandlerWithDB(t)).Streak; !got.Show || got.Count != 0 {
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
