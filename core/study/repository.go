package study

import (
	"context"
	"errors"
	"time"
)

// CardStore keeps one FSRS card per user, kind, item and direction.
type CardStore interface {
	// Get returns ok=false for an item never answered in that direction.
	Get(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string) (p Progress, ok bool, err error)

	// Upsert replaces any earlier row with the same user, kind, item and direction.
	Upsert(ctx context.Context, p Progress) error

	// RecordActivityDay marks the calendar date of day in its own location. Repeating
	// a day is not an error.
	RecordActivityDay(ctx context.Context, userID int64, day time.Time) error
}

type QueueReader interface {
	// Due returns cards due at or before now, the longest overdue first.
	Due(ctx context.Context, userID int64, kind ItemKind, direction string, now time.Time, limit int) ([]Progress, error)

	// SeenKeys returns the items that have a card in the direction, whatever its
	// state.
	SeenKeys(ctx context.Context, userID int64, kind ItemKind, direction string) (map[string]struct{}, error)

	// DueAcrossKinds returns due cards of every kind, the longest overdue first. Some
	// may be of items the app can no longer ask, so a count for the learner comes from
	// Scheduler.DueCounts.
	DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]Progress, error)
}

// ProgressReports summarizes progress for an app's own pages. The scheduler never
// calls it.
type ProgressReports interface {
	Stats(ctx context.Context, userID int64, kind ItemKind, now time.Time) (ProgressStats, error)

	// LearnedKeys returns the items whose every direction is in the Review state.
	LearnedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)

	// RetrievabilityFor returns each item's highest recall probability across its
	// directions. Items with no rows are absent.
	RetrievabilityFor(ctx context.Context, userID int64, kind ItemKind, now time.Time) (map[string]float64, error)

	// ItemProgress returns one row per direction, and none without an error for an
	// item never answered.
	ItemProgress(ctx context.Context, userID int64, kind ItemKind, itemKey string) ([]Progress, error)

	MostMissed(ctx context.Context, userID int64, kind ItemKind, limit int) ([]Progress, error)

	TouchedSince(ctx context.Context, userID int64, since time.Time) ([]Progress, error)

	// Streak counts consecutive active days in now's location. A day without practice
	// so far does not end a streak that reached yesterday.
	Streak(ctx context.Context, userID int64, now time.Time) (int, error)
}

// MarkReader is optional: a Scheduler whose store implements it applies the known,
// weak and next marks to the policy's MarkedKinds.
type MarkReader interface {
	MarksFor(ctx context.Context, userID int64) (map[string]string, error)
}

type MarkStore interface {
	MarkReader

	// Mark replaces the item's mark and never changes its card. The caller checks that
	// mark is one the scheduler knows.
	Mark(ctx context.Context, userID int64, itemKey, mark string) error

	// Unmark is not an error for an item without a mark.
	Unmark(ctx context.Context, userID int64, itemKey string) error

	// ApplyMarkWithResets saves the mark and every reset card in one transaction, or
	// nothing. The cards are written for userID whatever UserID they carry.
	ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []Progress) error
}

type NewItemStore interface {
	// DailyPlan returns the defaults, with Saved false, for a learner without a plan.
	DailyPlan(ctx context.Context, userID int64, now time.Time) (DailyPlan, error)

	// IntroduceItem reports whether an item may be shown as new now. One with progress
	// or an earlier reservation is free; any other takes one of today's slots, and
	// ok=false means none is left.
	IntroduceItem(ctx context.Context, userID int64, kind ItemKind, itemKey string, now time.Time) (ok bool, err error)

	// IntroducedKeys returns the items that have progress in any direction or a
	// reservation from IntroduceItem.
	IntroducedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)
}

type DailyPlanStore interface {
	NewItemStore

	SaveDailyPlan(ctx context.Context, userID int64, p DailyPlan) error

	// AllowMoreToday makes room for count more new items today and keeps the saved
	// limit. It does nothing while today still has room, so a repeated request adds
	// nothing.
	AllowMoreToday(ctx context.Context, userID int64, count int, now time.Time) error

	// InitializeDailyPlan leaves a plan the learner already has as it is.
	InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error
}

// AnswerHistory is optional: a Scheduler whose store implements it can count answers
// and limit how fast a new direction starts.
type AnswerHistory interface {
	// AnswersSince returns the oldest answer first.
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]AnswerRecord, error)
}

// RestStore is optional: a Scheduler whose store implements it applies the policy's
// RestRule.
type RestStore interface {
	MissesSince(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, since time.Time) ([]time.Time, error)

	// RestingCards returns the cards whose rest ends after now, the first to come back
	// leading.
	RestingCards(ctx context.Context, userID int64, now time.Time) ([]Progress, error)

	// EndRest makes a resting card due now, and reports false for a card that is not
	// resting.
	EndRest(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, now time.Time) (bool, error)
}

// ErrStaleProgress asks the scheduler to work the answer out again from the latest
// card.
var ErrStaleProgress = errors.New("card changed during answer")

// ErrAnswerConflict means the request ID was saved with a different answer, so
// retrying cannot succeed.
var ErrAnswerConflict = errors.New("answer request ID reused with different answer")

// AnswerRecorder saves an answer once per user and request ID. Both writes look for
// the ID in the transaction that adds the history: the same fingerprint again succeeds
// without writing, another one is ErrAnswerConflict. They return ErrStaleProgress when
// the stored card is no longer prev. An empty ID is never looked up.
type AnswerRecorder interface {
	AnswerRecorded(ctx context.Context, userID int64, requestID, fingerprint string) (bool, error)

	RecordAnswerOnce(ctx context.Context, prev, next Progress, correct bool, mode InputMode, isNew bool, requestID, fingerprint string) error

	// RecordPractice saves the history entry and leaves the card alone.
	RecordPractice(ctx context.Context, prev Progress, mode InputMode, now time.Time, requestID, fingerprint string) error
}
