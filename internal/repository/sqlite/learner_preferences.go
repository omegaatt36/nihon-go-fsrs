package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// LearnerPreferences returns the learner's opaque settings and study prefs.
func (s *Store) LearnerPreferences(ctx context.Context, userID int64) (domain.LearnerPreferences, bool, error) {
	var settings, prefs string
	err := s.db.QueryRowContext(ctx, `SELECT settings, prefs FROM learner_preferences WHERE user_id=?`, userID).Scan(&settings, &prefs)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.LearnerPreferences{}, false, nil
	}
	if err != nil {
		return domain.LearnerPreferences{}, false, fmt.Errorf("sqlite: learner preferences: %w", err)
	}
	return domain.LearnerPreferences{Settings: json.RawMessage(settings), Prefs: json.RawMessage(prefs)}, true, nil
}

// SaveLearnerPreferences replaces the learner's settings and prefs in one row.
func (s *Store) SaveLearnerPreferences(ctx context.Context, userID int64, preferences domain.LearnerPreferences) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO learner_preferences(user_id, settings, prefs, updated_at)
VALUES(?,?,?,?)
ON CONFLICT(user_id) DO UPDATE SET
    settings=excluded.settings,
    prefs=excluded.prefs,
    updated_at=excluded.updated_at`,
		userID, string(preferences.Settings), string(preferences.Prefs), formatTime(time.Now()))
	if err != nil {
		return fmt.Errorf("sqlite: save learner preferences: %w", err)
	}
	return nil
}
