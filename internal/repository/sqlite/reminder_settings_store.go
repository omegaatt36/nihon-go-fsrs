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
	return domain.ReminderSettings{Enabled: enabled, MinuteOfDay: minuteOfDay, Timezone: timezone}, nil
}

// Save persists userID's settings.
func (s ReminderSettingsStore) Save(ctx context.Context, userID int64, settings domain.ReminderSettings) error {
	if err := settings.Validate(); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	if err := s.Store.UpsertReminderSettings(ctx, userID, settings.Enabled, settings.MinuteOfDay, settings.Timezone); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	return nil
}
