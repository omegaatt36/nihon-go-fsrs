package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

func (s *Store) RecordActivityDay(ctx context.Context, userID int64, day time.Time) error {
	if err := s.queries.RecordActivityDay(ctx, sqlitedb.RecordActivityDayParams{UserID: userID, Day: formatDate(day)}); err != nil {
		return fmt.Errorf("sqlite: record activity day: %w", err)
	}
	return nil
}

func (s *Store) ActivityDays(ctx context.Context, userID int64) ([]string, error) {
	days, err := s.queries.ActivityDays(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: activity days: %w", err)
	}
	return days, nil
}

func (s *Store) Streak(ctx context.Context, userID int64, now time.Time) (int, error) {
	days, err := s.ActivityDays(ctx, userID)
	if err != nil {
		return 0, err
	}
	return domain.Streak(days, now), nil
}
