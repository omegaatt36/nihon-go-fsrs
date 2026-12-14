package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

// UpsertReminderSettings persists the per-user reminder settings, inserting
// or updating the single row keyed by userID.
func (s *Store) UpsertReminderSettings(ctx context.Context, userID int64, enabled bool, minuteOfDay int, timezone string) error {
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}
	params := sqlitedb.UpsertReminderSettingsParams{
		UserID:      userID,
		Enabled:     int64(enabledInt),
		MinuteOfDay: int64(minuteOfDay),
		Timezone:    timezone,
	}
	if err := s.queries.UpsertReminderSettings(ctx, params); err != nil {
		return fmt.Errorf("sqlite: upsert reminder settings: %w", err)
	}
	return nil
}

// ReminderSettings reports the per-user reminder settings. found is false
// when no row exists, which the spec treats as reminder-disabled.
func (s *Store) ReminderSettings(ctx context.Context, userID int64) (enabled bool, minuteOfDay int, timezone string, found bool, err error) {
	row, err := s.queries.ReminderSettings(ctx, userID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, 0, "", false, nil
		}
		return false, 0, "", false, fmt.Errorf("sqlite: reminder settings: %w", err)
	}
	return row.Enabled == 1, int(row.MinuteOfDay), row.Timezone, true, nil
}
