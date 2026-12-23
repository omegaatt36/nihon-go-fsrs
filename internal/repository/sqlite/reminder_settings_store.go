package sqlite

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// ReminderSettingsStore is the domain.ReminderSettingsStore over a Store, whose
// own methods deal in rows.
type ReminderSettingsStore struct {
	Store *Store
}

// Get returns userID's settings, or the defaults for a user with no stored row.
func (s ReminderSettingsStore) Get(ctx context.Context, userID int64) (domain.ReminderSettings, error) {
	enabled, minuteOfDay, timezone, found, err := s.Store.ReminderSettings(ctx, userID)
	if err != nil {
		return domain.ReminderSettings{}, fmt.Errorf("get reminder settings for user %d: %w", userID, err)
	}
	if !found {
		return domain.DefaultReminderSettings(), nil
	}
	settings := domain.ReminderSettings{Enabled: enabled, MinuteOfDay: minuteOfDay, Timezone: timezone}
	if err := s.Store.db.QueryRowContext(ctx, `SELECT telegram FROM reminder_settings WHERE user_id=?`, userID).Scan(&settings.Telegram); err != nil {
		return domain.ReminderSettings{}, fmt.Errorf("get reminder settings for user %d: %w", userID, err)
	}
	return settings, nil
}

// Save persists userID's settings.
func (s ReminderSettingsStore) Save(ctx context.Context, userID int64, settings domain.ReminderSettings) error {
	if err := settings.Validate(); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	if err := s.Store.UpsertReminderSettings(ctx, userID, settings.Enabled, settings.MinuteOfDay, settings.Timezone); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	if _, err := s.Store.db.ExecContext(ctx, `UPDATE reminder_settings SET telegram=? WHERE user_id=?`, settings.Telegram, userID); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	return nil
}
