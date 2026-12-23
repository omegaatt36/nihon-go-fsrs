package telegrambot

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
)

// SQLiteSettingsStore adapts the sqlite store's concrete reminder-settings
// methods to the webapp ReminderSettingsStore interface. It lives in bot (not
// webapp) so webapp never imports the sqlite repository.
type SQLiteSettingsStore struct {
	Store *sqlite.Store
}

// Get returns userID's settings, or the defaults for a user with no stored row.
func (s SQLiteSettingsStore) Get(ctx context.Context, userID int64) (domain.ReminderSettings, error) {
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
func (s SQLiteSettingsStore) Save(ctx context.Context, userID int64, settings domain.ReminderSettings) error {
	if err := settings.Validate(); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	if err := s.Store.UpsertReminderSettings(ctx, userID, settings.Enabled, settings.MinuteOfDay, settings.Timezone); err != nil {
		return fmt.Errorf("save reminder settings for user %d: %w", userID, err)
	}
	return nil
}
