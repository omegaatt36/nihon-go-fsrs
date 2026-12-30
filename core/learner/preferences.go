package learner

import (
	"context"
	"encoding/json"
)

// Preferences are what the learner set in an app. Only the app knows what is inside, so a
// store keeps them as they are.
type Preferences struct {
	Settings json.RawMessage
	Prefs    json.RawMessage
}

type PreferencesStore interface {
	LearnerPreferences(ctx context.Context, userID int64) (Preferences, bool, error)
	SaveLearnerPreferences(ctx context.Context, userID int64, preferences Preferences) error
}
