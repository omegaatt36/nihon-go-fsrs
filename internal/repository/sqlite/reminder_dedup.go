package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

const dateLayout = "2006-01-02"

func formatDate(t time.Time) string {
	return t.Format(dateLayout)
}

func (s *Store) MarkReminderSent(ctx context.Context, userID int64, day time.Time) error {
	if err := s.queries.MarkReminderSent(ctx, sqlitedb.MarkReminderSentParams{UserID: userID, Day: formatDate(day)}); err != nil {
		return fmt.Errorf("sqlite: mark reminder sent: %w", err)
	}
	return nil
}

func (s *Store) ReminderSent(ctx context.Context, userID int64, day time.Time) (bool, error) {
	n, err := s.queries.ReminderSentCount(ctx, sqlitedb.ReminderSentCountParams{UserID: userID, Day: formatDate(day)})
	if err != nil {
		return false, fmt.Errorf("sqlite: reminder sent count: %w", err)
	}
	return n > 0, nil
}
