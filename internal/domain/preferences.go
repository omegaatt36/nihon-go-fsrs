package domain

import (
	"context"
	"encoding/json"
)

type LearnerPreferences struct {
	Settings json.RawMessage
	Prefs    json.RawMessage
}

type LearnerPreferencesStore interface {
	LearnerPreferences(ctx context.Context, userID int64) (LearnerPreferences, bool, error)
	SaveLearnerPreferences(ctx context.Context, userID int64, preferences LearnerPreferences) error
}
