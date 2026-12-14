package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite/sqlitedb"
)

// dateLayout is the reminder_dedup on-disk format: the local calendar date,
// so string equality matches calendar-day equality in the user's timezone.
const dateLayout = "2006-01-02"

func formatDate(t time.Time) string {
	return t.Format(dateLayout)
}

// MarkReminderSent records that a daily reminder was successfully sent to
// the given user on the local calendar date of day. Repeating a mark for
// the same (user, day) is a no-op.
func (s *Store) MarkReminderSent(ctx context.Context, userID int64, day time.Time) error {
	if err := s.queries.MarkReminderSent(ctx, sqlitedb.MarkReminderSentParams{UserID: userID, Day: formatDate(day)}); err != nil {
		return fmt.Errorf("sqlite: mark reminder sent: %w", err)
	}
	return nil
}

// ReminderSent reports whether a reminder was already successfully sent to
// the given user on the local calendar date of day.
func (s *Store) ReminderSent(ctx context.Context, userID int64, day time.Time) (bool, error) {
	n, err := s.queries.ReminderSentCount(ctx, sqlitedb.ReminderSentCountParams{UserID: userID, Day: formatDate(day)})
	if err != nil {
		return false, fmt.Errorf("sqlite: reminder sent count: %w", err)
	}
	return n > 0, nil
}
