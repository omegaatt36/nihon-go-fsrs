package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

// RecordActivityDay marks that the given user was active on the local
// calendar date of day. Repeating a record for the same (user, day)
// is a no-op, so best-effort daily callers stay idempotent.
func (s *Store) RecordActivityDay(ctx context.Context, userID int64, day time.Time) error {
	if err := s.queries.RecordActivityDay(ctx, sqlitedb.RecordActivityDayParams{UserID: userID, Day: formatDate(day)}); err != nil {
		return fmt.Errorf("sqlite: record activity day: %w", err)
	}
	return nil
}

// ActivityDays returns the user's distinct active calendar dates as
// learner-local 'YYYY-MM-DD' strings, ordered ascending. Callers compute
// the streak from this compact set; day strings are never UTC.
func (s *Store) ActivityDays(ctx context.Context, userID int64) ([]string, error) {
	days, err := s.queries.ActivityDays(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: activity days: %w", err)
	}
	return days, nil
}

// Streak surfaces the domain streak computation over the user's activity days
// now is interpreted in the learner's location, matching the reminder bot's
// local-day semantics.
func (s *Store) Streak(ctx context.Context, userID int64, now time.Time) (int, error) {
	days, err := s.ActivityDays(ctx, userID)
	if err != nil {
		return 0, err
	}
	return domain.Streak(days, now), nil
}
