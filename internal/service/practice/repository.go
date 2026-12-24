package practice

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// ProgressRepository is the store behind Scheduler: what the core scheduler
// needs, and what this app's own pages and housekeeping read and write.
type ProgressRepository interface {
	study.SchedulerStore
	study.DailyPlanStore
	study.MarkStore
	study.AnswerHistory
	study.ProgressReports
	study.RestStore

	// RecallReport compares how often reviews were right with the share the
	// scheduler aims at.
	RecallReport(ctx context.Context, userID int64, now time.Time) (study.RecallReport, error)

	// LearnedKeysIn returns the ItemKeys of kind in review in direction,
	// whatever state their other directions are in.
	LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error)

	// LearnedAt maps each item of kind whose every direction is in review to
	// the time it got there.
	LearnedAt(ctx context.Context, userID int64, kind study.ItemKind) (map[string]time.Time, error)

	// ActivityDays lists the learner's active 'YYYY-MM-DD' days, oldest first.
	ActivityDays(ctx context.Context, userID int64) ([]string, error)

	// ResetKind erases the learner's progress, new-item reservations, and answer
	// history for one drill in a single transaction, so the drill starts over as
	// if never practiced. Word marks, streaks, and other drills are untouched.
	ResetKind(ctx context.Context, userID int64, kind study.ItemKind) error

	// DeleteGuestProgressBefore purges progress rows with a negative UserID
	// (guest namespace) whose last_seen is older than before, and everything
	// else kept for guests left with no progress who can no longer come back,
	// in one transaction.
	DeleteGuestProgressBefore(ctx context.Context, before time.Time) error
}
