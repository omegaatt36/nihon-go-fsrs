package sqlite

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestUpsertReminderSettingsInsertThenUpdate(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if err := s.UpsertReminderSettings(ctx, 42, true, 540, "Asia/Tokyo"); err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	enabled, minute, zone, found, err := s.ReminderSettings(ctx, 42)
	if err != nil || !found {
		t.Fatalf("after insert: found=%v err=%v, want true/nil", found, err)
	}
	if !enabled || minute != 540 || zone != "Asia/Tokyo" {
		t.Errorf("after insert = enabled=%v minute=%d zone=%q, want true/540/Asia/Tokyo", enabled, minute, zone)
	}

	if err := s.UpsertReminderSettings(ctx, 42, false, 720, "America/New_York"); err != nil {
		t.Fatalf("second upsert: %v", err)
	}
	enabled, minute, zone, found, err = s.ReminderSettings(ctx, 42)
	if err != nil || !found {
		t.Fatalf("after update: found=%v err=%v, want true/nil", found, err)
	}
	if enabled || minute != 720 || zone != "America/New_York" {
		t.Errorf("after update = enabled=%v minute=%d zone=%q, want false/720/America/New_York", enabled, minute, zone)
	}
}

func TestUpsertReminderSettingsKeepsSingleRowPerUser(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	for i := range 3 {
		if err := s.UpsertReminderSettings(ctx, 7, i%2 == 0, 300+i, "Asia/Taipei"); err != nil {
			t.Fatalf("upsert %d: %v", i, err)
		}
	}

	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM reminder_settings WHERE user_id = ?", 7).Scan(&count); err != nil {
		t.Fatalf("count rows: %v", err)
	}
	if count != 1 {
		t.Errorf("row count after repeated upserts = %d, want 1", count)
	}
}

func TestReminderSettingsDefaultsOnMissingColumns(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	if _, err := s.db.ExecContext(ctx, "INSERT INTO reminder_settings (user_id) VALUES (?)", 9); err != nil {
		t.Fatalf("insert defaults-only row: %v", err)
	}

	enabled, minute, zone, found, err := s.ReminderSettings(ctx, 9)
	if err != nil || !found {
		t.Fatalf("read defaults row: found=%v err=%v", found, err)
	}
	if enabled || minute != 330 || zone != "Asia/Taipei" {
		t.Errorf("defaults = enabled=%v minute=%d zone=%q, want false/330/Asia/Taipei", enabled, minute, zone)
	}
}

func TestReminderSettingsMissingUserReportsNotFound(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	enabled, minute, zone, found, err := s.ReminderSettings(ctx, 12345)
	if err != nil {
		t.Fatalf("missing user lookup: %v", err)
	}
	if found {
		t.Error("found = true for a user with no settings row, want false")
	}
	if enabled || minute != 0 || zone != "" {
		t.Errorf("missing user = enabled=%v minute=%d zone=%q, want zero values", enabled, minute, zone)
	}
}

// Rows written before IANA zones carry only an offset: the upgrade must keep
// their other settings and restart the zone at the old default.
func TestTimezoneMigrationReplacesOffsetColumns(t *testing.T) {
	ctx := context.Background()
	path := t.TempDir() + "/legacy.db"
	seedLegacyDB(t, path, migrationIndex(t, migrationTimezone), func(db *sql.DB) {
		mustExec(t, db, "INSERT INTO reminder_settings (user_id, enabled, minute_of_day, utc_offset_minutes) VALUES (1, 1, 600, 540)")
		mustExec(t, db, "INSERT INTO daily_plan_settings (user_id, new_limit, minutes, utc_offset_minutes) VALUES (1, 9, 30, 540)")
	})

	s, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open legacy: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	enabled, minute, zone, found, err := s.ReminderSettings(ctx, 1)
	if err != nil || !found || !enabled || minute != 600 || zone != "Asia/Taipei" {
		t.Errorf("reminder after migration = (%v, %d, %q, found=%v, err=%v), want (true, 600, Asia/Taipei)", enabled, minute, zone, found, err)
	}
	plan, err := s.DailyPlan(ctx, 1, time.Now())
	if err != nil || plan.NewLimit != 9 || plan.Timezone != "Asia/Taipei" {
		t.Errorf("plan after migration = %+v, err=%v", plan, err)
	}
	for _, table := range []string{"reminder_settings", "daily_plan_settings"} {
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM pragma_table_info(?) WHERE name='utc_offset_minutes'", table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s still has utc_offset_minutes", table)
		}
	}
}
