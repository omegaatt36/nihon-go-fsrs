package telegrambot

import (
	"context"
	"time"
)

// ReminderDedup records, per user and local calendar date, whether a daily
// reminder was already successfully sent, keeping the reminder from firing
// twice on the same day.
type ReminderDedup interface {
	// MarkSent persists that a reminder reached userID on day.
	MarkSent(ctx context.Context, userID int64, day time.Time) error
	// Marked reports whether a reminder was already sent to userID on day.
	Marked(ctx context.Context, userID int64, day time.Time) (bool, error)
}
