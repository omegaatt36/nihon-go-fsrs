package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// Seeds a DB one version behind the daily_activity migration by replaying the
// real migration history up to that step. Replaying (not trimming the current
// schema) matters because later migrations, like the timezone ALTERs, cannot
// run twice.
func seedPreDailyActivityDB(t *testing.T, path string) {
	t.Helper()
	seedLegacyDB(t, path, migrationIndex(t, migrationAddDailyActivity), func(db *sql.DB) {
		mustExec(t, db, "INSERT INTO reminder_dedup (user_id, day) VALUES (7, '2026-08-28')")
	})
}

// A fresh install applies schema_current.sql directly, so the table must
// already exist with its dedup key.
func TestDailyActivityTableOnFreshDB(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	if _, err := s.db.ExecContext(ctx, `INSERT INTO daily_activity (user_id, day) VALUES (1, '2026-08-29')`); err != nil {
		t.Fatalf("insert first activity day: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO daily_activity (user_id, day) VALUES (1, '2026-08-29')`); err == nil {
		t.Fatal("same-day duplicate insert succeeded; PK (user_id, day) must dedup")
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO daily_activity (user_id, day) VALUES (2, '2026-08-29')`); err != nil {
		t.Fatalf("insert other user same day: %v", err)
	}

	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version: %v", err)
	}
	if version != len(migrations) {
		t.Errorf("user_version = %d, want %d (len(migrations))", version, len(migrations))
	}
}

// A deployed DB upgraded in place gains the table without losing earlier
// data or replaying anything destructive.
func TestDailyActivityMigrationOnLegacyDB(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "pre-daily-activity.db")
	seedPreDailyActivityDB(t, path)

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open (upgrades a pre-daily-activity DB) failed: %v", err)
	}
	defer s.Close()

	var version int
	if err := s.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("read user_version after migration: %v", err)
	}
	if version != len(migrations) {
		t.Errorf("user_version after migration = %d, want %d (len(migrations))", version, len(migrations))
	}

	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM daily_activity").Scan(&count); err != nil {
		t.Fatalf("count daily_activity rows: %v", err)
	}
	if count != 0 {
		t.Errorf("daily_activity row count = %d, want 0 on a freshly migrated table", count)
	}

	// Existing data must survive the upgrade untouched.
	var reminderCount int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM reminder_dedup").Scan(&reminderCount); err != nil {
		t.Fatalf("count reminder_dedup rows: %v", err)
	}
	if reminderCount != 1 {
		t.Errorf("reminder_dedup row count = %d, want 1 — upgrade must not lose data", reminderCount)
	}

	// Re-opening an already-migrated DB must be a no-op.
	if err := s.Close(); err != nil {
		t.Fatalf("close after migration: %v", err)
	}
	s2, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open on an already-migrated DB failed: %v", err)
	}
	defer s2.Close()

	if _, err := s2.db.ExecContext(ctx, `INSERT INTO daily_activity (user_id, day) VALUES (1, '2026-08-29')`); err != nil {
		t.Fatalf("insert into daily_activity after re-open: %v", err)
	}
}

func TestRecordActivityDayIdempotent(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	day := time.Date(2026, 8, 27, 9, 0, 0, 0, time.UTC)

	if err := s.RecordActivityDay(ctx, 42, day); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := s.RecordActivityDay(ctx, 42, day); err != nil {
		t.Fatalf("re-record same (user, day): %v", err)
	}

	days, err := s.ActivityDays(ctx, 42)
	if err != nil {
		t.Fatalf("activity days: %v", err)
	}
	if len(days) != 1 || days[0] != "2026-08-27" {
		t.Fatalf("days = %v, want [2026-08-27]", days)
	}
}

func TestActivityDaysOrderedAndIsolated(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	// Insert out of order; the store must return them ascending.
	for _, d := range []time.Time{
		time.Date(2026, 8, 29, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC),
	} {
		if err := s.RecordActivityDay(ctx, 1, d); err != nil {
			t.Fatalf("record %v: %v", d, err)
		}
	}

	days, err := s.ActivityDays(ctx, 1)
	if err != nil {
		t.Fatalf("activity days: %v", err)
	}
	want := []string{"2026-08-27", "2026-08-28", "2026-08-29"}
	if len(days) != len(want) {
		t.Fatalf("days = %v, want %v", days, want)
	}
	for i := range want {
		if days[i] != want[i] {
			t.Fatalf("days = %v, want %v", days, want)
		}
	}

	// A second user's activity must not leak into the first user's list.
	if err := s.RecordActivityDay(ctx, 2, time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("record other user: %v", err)
	}
	if days, _ := s.ActivityDays(ctx, 1); len(days) != 3 {
		t.Fatalf("other user's day leaked in: %v", days)
	}

	// A user with no activity gets an empty, non-error result.
	empty, err := s.ActivityDays(ctx, 3)
	if err != nil {
		t.Fatalf("activity days for inactive user: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("days = %v, want empty", empty)
	}
}

// The key is the calendar date in day's own location, matching the
// reminder_dedup timezone contract: day strings are learner-local dates.
func TestRecordActivityDayKeysByLocalCalendarDate(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	jst := time.FixedZone("JST", 9*3600)
	morningJST := time.Date(2026, 8, 27, 0, 30, 0, 0, jst)

	if err := s.RecordActivityDay(ctx, 1, morningJST); err != nil {
		t.Fatalf("record: %v", err)
	}

	days, err := s.ActivityDays(ctx, 1)
	if err != nil {
		t.Fatalf("activity days: %v", err)
	}
	if len(days) != 1 || days[0] != "2026-08-27" {
		t.Fatalf("days = %v, want [2026-08-27] (JST calendar date)", days)
	}
}

// The activity day written for an instant must equal the calendar day
// the reminder bot computes for that same instant (reminder.go's
// time.Date(..., now.Location()) pattern) and be the same day the bot's
// dedup keys, so streak and reminder never disagree about "today".
func TestRecordActivityDayMatchesReminderBotDayKey(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	// 00:30 JST is already Aug 27 locally but still Aug 26 in UTC: a UTC mixup
	// would land the activity day and the reminder day a day apart.
	jst := time.FixedZone("JST", 9*3600)
	answerInstant := time.Date(2026, 8, 27, 0, 30, 0, 0, jst)

	// The bot's own day computation, replicated verbatim from runCycle.
	botDay := time.Date(answerInstant.Year(), answerInstant.Month(), answerInstant.Day(), 0, 0, 0, 0, answerInstant.Location())
	if got, want := botDay.Format("2006-01-02"), "2026-08-27"; got != want {
		t.Fatalf("bot day = %q, want %q (UTC mixup would say 2026-08-26)", got, want)
	}

	if err := s.RecordActivityDay(ctx, 5, answerInstant); err != nil {
		t.Fatalf("record: %v", err)
	}
	days, err := s.ActivityDays(ctx, 5)
	if err != nil {
		t.Fatalf("activity days: %v", err)
	}
	if len(days) != 1 || days[0] != botDay.Format("2006-01-02") {
		t.Fatalf("activity day = %v, want [%s] (the bot's computed calendar day)", days, botDay.Format("2006-01-02"))
	}

	// The reminder dedup keys the same instant to the same calendar day.
	if err := s.MarkReminderSent(ctx, 5, answerInstant); err != nil {
		t.Fatalf("mark reminder sent: %v", err)
	}
	if sent, err := s.ReminderSent(ctx, 5, botDay); err != nil || !sent {
		t.Fatalf("ReminderSent with the bot's day = %v, %v; want true, nil (day keys diverged)", sent, err)
	}
}

// Streak is computed over the persisted ActivityDays on the learner-local
// calendar of now: a run through yesterday survives an inactive today.
func TestStoreStreakOverActivityDays(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	defer s.Close()

	for _, d := range []time.Time{
		time.Date(2026, 8, 26, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC), // gap on the 27th breaks the run
	} {
		if err := s.RecordActivityDay(ctx, 9, d); err != nil {
			t.Fatalf("record %v: %v", d, err)
		}
	}

	now := time.Date(2026, 8, 29, 10, 0, 0, 0, time.UTC)
	// today (the 29th) is inactive, so the run starts at yesterday (the 28th)
	// and stops at the gap on the 27th.
	got, err := s.Streak(ctx, 9, now)
	if err != nil {
		t.Fatalf("streak: %v", err)
	}
	if got != 1 {
		t.Fatalf("streak = %d, want 1 (yesterday only, gap on the 27th)", got)
	}

	// A user with no activity has a zero streak, not an error.
	if got, err := s.Streak(ctx, 10, now); err != nil || got != 0 {
		t.Fatalf("streak for inactive user = %d, %v; want 0, nil", got, err)
	}

	// A 2-day gap (last activity the day before yesterday) resets to zero at
	// the store level, matching the domain table's reset boundary.
	for _, d := range []time.Time{
		time.Date(2026, 8, 26, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 27, 0, 0, 0, 0, time.UTC),
	} {
		if err := s.RecordActivityDay(ctx, 11, d); err != nil {
			t.Fatalf("record %v for reset user: %v", d, err)
		}
	}
	if got, err := s.Streak(ctx, 11, now); err != nil || got != 0 {
		t.Fatalf("streak after 2-day gap = %d, %v; want 0, nil", got, err)
	}
}
