package sqlite

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
)

type ReminderSettingsStore struct {
	Store *Store
}

func (s ReminderSettingsStore) Get(ctx context.Context, userID int64) (learner.ReminderSettings, error) {
	enabled, minuteOfDay, timezone, found, err := s.Store.ReminderSettings(ctx, userID)
	if err != nil {
		return learner.ReminderSettings{}, fmt.Errorf("get reminder settings for user %d: %w", userID, err)
	}
	if !found {
		return learner.DefaultReminderSettings(), nil
	}
	settings := learner.ReminderSettings{Enabled: enabled, MinuteOfDay: minuteOfDay, Timezone: timezone}
	if err := s.Store.db.QueryRowContext(ctx, `SELECT telegram FROM reminder_settings WHERE user_id=?`, userID).Scan(&settings.Telegram); err != nil {
		return learner.ReminderSettings{}, fmt.Errorf("get reminder settings for user %d: %w", userID, err)
	}
	return settings, nil
}

func (s ReminderSettingsStore) Save(ctx context.Context, userID int64, settings learner.ReminderSettings) error {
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
