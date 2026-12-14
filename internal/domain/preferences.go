package domain

import (
	"context"
	"encoding/json"
)

// LearnerPreferences mirrors the browser's drill settings and study
// preferences so they survive a device change and so the server can choose a
// typed or choice question when serving the mixed review queue.
//
// The two blobs stay opaque JSON: the browser owns their shape, and a new
// drill setting must not require a schema migration.
type LearnerPreferences struct {
	Settings json.RawMessage
	Prefs    json.RawMessage
}

// LearnerPreferencesStore persists one learner's preferences.
type LearnerPreferencesStore interface {
	// LearnerPreferences returns the stored preferences; found is false when
	// the learner has never saved any.
	LearnerPreferences(ctx context.Context, userID int64) (LearnerPreferences, bool, error)
	// SaveLearnerPreferences replaces every stored preference for the learner.
	SaveLearnerPreferences(ctx context.Context, userID int64, preferences LearnerPreferences) error
}
