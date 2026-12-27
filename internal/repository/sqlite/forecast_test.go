package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var forecastLoc = time.FixedZone("JST", 9*3600)

var forecastNow = time.Date(2026, 8, 29, 10, 0, 0, 0, forecastLoc)

func seedDue(t *testing.T, s *Store, userID int64, kind study.ItemKind, key string, due time.Time) {
	t.Helper()
	p := study.Progress{UserID: userID, ItemKind: kind, ItemKey: key, Direction: "rev", DueAt: due, LastSeen: due}
	if err := s.Upsert(context.Background(), p); err != nil {
		t.Fatalf("seed %s %s due %v: %v", kind, key, due, err)
	}
}

func forecast(t *testing.T, s *Store, userID int64, days int) ([]study.ForecastDay, error) {
	t.Helper()
	everything := func(study.DueItem) (bool, error) { return true, nil }
	return study.NewScheduler(s, study.Policy{}).Forecast(t.Context(), userID, forecastNow, days, everything)
}

func seedForecast(t *testing.T, s *Store) {
	t.Helper()
	d := func(dayOffset, hour int) time.Time {
		return time.Date(2026, 8, 29+dayOffset, hour, 0, 0, 0, forecastLoc)
	}
	seedDue(t, s, 1, domain.ItemKana, "あ", d(-2, 12))
	seedDue(t, s, 1, domain.ItemVocab, "eat", d(-1, 23))
	seedDue(t, s, 1, domain.ItemVerb, "miru", d(0, 5))
	seedDue(t, s, 1, domain.ItemParticle, "wa", d(1, 0))
	seedDue(t, s, 1, domain.ItemCloze, "ga", d(2, 12))
	seedDue(t, s, 1, domain.ItemKana, "い", d(3, 12))
	seedDue(t, s, 1, domain.ItemVocab, "see", d(5, 12))
	seedDue(t, s, 1, domain.ItemVerb, "taberu", d(7, 0))
	seedDue(t, s, 1, domain.ItemParticle, "ni", d(8, 12))
	seedDue(t, s, 2, domain.ItemKana, "う", d(1, 12))
}

func TestForecastBucketsLearnerLocalDays(t *testing.T) {
	s := openTestStore(t)
	seedForecast(t, s)

	got, err := forecast(t, s, 1, 7)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}

	want := []study.ForecastDay{
		{Date: "2026-08-29", DueCount: 3},
		{Date: "2026-08-30", DueCount: 1},
		{Date: "2026-08-31", DueCount: 1},
		{Date: "2026-09-01", DueCount: 1},
		{Date: "2026-09-02", DueCount: 0},
		{Date: "2026-09-03", DueCount: 1},
		{Date: "2026-09-04", DueCount: 0},
	}
	if len(got) != len(want) {
		t.Fatalf("forecast = %v, want %d buckets", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bucket %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestForecastTruncatesToDays(t *testing.T) {
	s := openTestStore(t)
	seedForecast(t, s)

	got, err := forecast(t, s, 1, 3)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}
	want := []study.ForecastDay{
		{Date: "2026-08-29", DueCount: 3},
		{Date: "2026-08-30", DueCount: 1},
		{Date: "2026-08-31", DueCount: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("forecast = %v, want %d buckets", got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bucket %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestForecastIsolatedPerUser(t *testing.T) {
	s := openTestStore(t)
	seedForecast(t, s)

	got, err := forecast(t, s, 2, 7)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}
	if len(got) != 7 {
		t.Fatalf("forecast = %v, want 7 buckets", got)
	}
	for i, day := range got {
		if day.Date != formatDate(forecastNow.AddDate(0, 0, i)) {
			t.Errorf("bucket %d date = %q, want learner-local %q", i, day.Date, formatDate(forecastNow.AddDate(0, 0, i)))
		}
		if day.DueCount != 0 && i != 1 {
			t.Errorf("bucket %d = %+v, want zero (only the +1 row belongs to user 2)", i, day)
		}
	}
}

func TestForecastEmptyUserAllZeros(t *testing.T) {
	s := openTestStore(t)

	got, err := forecast(t, s, 42, 7)
	if err != nil {
		t.Fatalf("forecast: %v", err)
	}
	if len(got) != 7 {
		t.Fatalf("forecast = %v, want 7 buckets", got)
	}
	for i, day := range got {
		if day.DueCount != 0 {
			t.Errorf("bucket %d = %+v, want zero count", i, day)
		}
	}
}

func TestForecastNonPositiveDays(t *testing.T) {
	s := openTestStore(t)

	got, err := forecast(t, s, 1, 0)
	if err != nil {
		t.Fatalf("forecast days=0: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("forecast days=0 = %v, want empty", got)
	}
}
