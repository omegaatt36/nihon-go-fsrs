package study

import (
	"context"
	"errors"
	"time"
)

// The interfaces below are small so that an app implements only what it uses.
// SchedulerStore names the ones a Scheduler needs. In all of them direction is
// the raw string of the caller's drill type, never a new enum.

// CardStore keeps one FSRS card per item and direction.
type CardStore interface {
	// Get returns the stored Progress for the item and direction, or
	// ok=false if never answered in that direction.
	Get(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string) (p Progress, ok bool, err error)

	// Upsert persists p, replacing any prior row for the same
	// (UserID, ItemKind, ItemKey, Direction).
	Upsert(ctx context.Context, p Progress) error

	// RecordActivityDay marks the learner active on the local calendar date
	// of day. Repeating the same (user, day) is a no-op.
	RecordActivityDay(ctx context.Context, userID int64, day time.Time) error
}

// QueueReader reads what the scheduler chooses from.
type QueueReader interface {
	// Due returns up to limit items due at or before now for the direction,
	// ordered by due_at ascending.
	Due(ctx context.Context, userID int64, kind ItemKind, direction string, now time.Time, limit int) ([]Progress, error)

	// SeenKeys returns the ItemKeys ever answered in the direction, so
	// callers can compute a new-item pool as pool minus seen.
	SeenKeys(ctx context.Context, userID int64, kind ItemKind, direction string) (map[string]struct{}, error)

	// DueAcrossKinds returns up to limit items due at or before now across every kind and direction,
	// most-overdue first. Each row carries its own ItemKind and Direction.
	DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]Progress, error)
}

// ProgressReports summarizes progress for an app's own pages. The scheduler
// never calls it.
type ProgressReports interface {
	// Stats summarizes overall progress for one learner and item kind.
	Stats(ctx context.Context, userID int64, kind ItemKind, now time.Time) (ProgressStats, error)

	// LearnedKeys returns the ItemKeys whose every direction is in the Review
	// state, for scoping progress bars to the current practice set. An item
	// still being learned or relearned in any direction is not learned.
	LearnedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)

	// RetrievabilityFor returns each ItemKey's highest retrievability at now
	// across every direction, for browse-style views that show a word's best
	// recall rather than its weakest. Keys with no rows are absent from the map.
	RetrievabilityFor(ctx context.Context, userID int64, kind ItemKind, now time.Time) (map[string]float64, error)

	// ItemProgress returns every direction's progress row for one item, so
	// detail views can show retrievability/correct/wrong/due per direction. An item
	// with no rows yields an empty slice, not an error.
	ItemProgress(ctx context.Context, userID int64, kind ItemKind, itemKey string) ([]Progress, error)

	// MostMissed returns up to limit items ordered by wrong-answer count descending.
	MostMissed(ctx context.Context, userID int64, kind ItemKind, limit int) ([]Progress, error)

	// DueCounts returns each ItemKind's count of due rows at or before now.
	// A kind absent from the map has none.
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[ItemKind]int, error)

	// TouchedSince returns every progress row last answered at or after
	// since, across every kind and direction, newest first.
	TouchedSince(ctx context.Context, userID int64, since time.Time) ([]Progress, error)

	// Streak returns the learner's current consecutive active-day count,
	// counted on the learner's local calendar days: today or yesterday
	// must be active for a non-zero streak. now anchors "today".
	Streak(ctx context.Context, userID int64, now time.Time) (int, error)

	// Forecast returns due-item counts for the days learner-local calendar
	// days starting with today: overdue rows (due_at before today's local
	// midnight) count into today's bucket, zero-count days are present, and
	// every item kind is included. now anchors "today" in its own location.
	Forecast(ctx context.Context, userID int64, now time.Time, days int) ([]ForecastDay, error)
}

// MarkReader reads the marks learners put on items. A Scheduler whose store
// implements it applies the policy's known, weak and next marks.
type MarkReader interface {
	// MarksFor returns every word mark the learner holds, keyed by item
	// key. Selection-time callers derive the set each mark names by
	// filtering on the mark values.
	MarksFor(ctx context.Context, userID int64) (map[string]string, error)
}

// MarkStore also changes marks, for an app that lets learners set them.
type MarkStore interface {
	MarkReader

	// Mark upserts the learner's word mark for itemKey. mark must be
	// one of the app's word marks; enforcing that is the caller's
	// job. Marks live separately from progress, so marking never changes memory state.
	Mark(ctx context.Context, userID int64, itemKey, mark string) error

	// Unmark deletes the learner's word mark for itemKey, returning the
	// item to unmarked selection. Unmarking an absent mark is a no-op.
	Unmark(ctx context.Context, userID int64, itemKey string) error

	// ApplyMarkWithResets stores the word mark and the caller-computed
	// progress resets in one transaction: either the mark and every reset
	// land, or nothing changes. Each reset's UserID is normalized to the
	// method's userID parameter, so mismatched UserIDs on the caller's
	// structs cannot write another user's rows. This backs the
	// reset-on-mark rule, which must never partially apply.
	ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []Progress) error
}

// NewItemStore limits how many new items a learner meets in a day.
type NewItemStore interface {
	// DailyPlan returns the learner's plan with today's introductions and extra items.
	DailyPlan(ctx context.Context, userID int64, now time.Time) (DailyPlan, error)

	// IntroduceItem reports whether itemKey may be shown as a new item now. An
	// item with progress or an earlier reservation is free; any other item takes
	// one of today's slots, and ok=false means none is left.
	IntroduceItem(ctx context.Context, userID int64, kind ItemKind, itemKey string, now time.Time) (ok bool, err error)

	// IntroducedKeys returns the ItemKeys of kind that have progress in any
	// direction or a daily-plan reservation.
	IntroducedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)
}

// DailyPlanStore also saves plans, for an app that lets learners change theirs.
type DailyPlanStore interface {
	NewItemStore

	// SaveDailyPlan stores the learner's plan settings.
	SaveDailyPlan(ctx context.Context, userID int64, p DailyPlan) error

	// AllowMoreToday makes room for count more new items on the learner's
	// current day and leaves the saved limit alone. It does nothing while today
	// still has room, so a repeated request adds nothing.
	AllowMoreToday(ctx context.Context, userID int64, count int, now time.Time) error

	// InitializeDailyPlan inserts defaults with the given timezone if the learner has no plan.
	InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error
}

// AnswerHistory reads back every answer a learner gave. A Scheduler whose
// store implements it can count answers and roll a direction out gradually.
type AnswerHistory interface {
	// AnswersSince returns the answers given at or after since, oldest first.
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]AnswerRecord, error)
}

// RestStore reads the misses behind a rest and lets an app show and end rests.
// A Scheduler whose store implements it applies the policy's RestRule.
type RestStore interface {
	// MissesSince returns when the learner answered the card wrong after since.
	MissesSince(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, since time.Time) ([]time.Time, error)

	// RestingCards returns the cards whose rest ends after now, the ones that
	// come back first leading.
	RestingCards(ctx context.Context, userID int64, now time.Time) ([]Progress, error)

	// EndRest makes a resting card due now. It reports false when the card is
	// not resting.
	EndRest(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, now time.Time) (bool, error)
}

// ErrStaleProgress asks the scheduler to recompute an answer from the latest card.
var ErrStaleProgress = errors.New("card changed during answer")

// ErrAnswerConflict reports a request ID that was already saved with a
// different answer. Retrying the request cannot succeed.
var ErrAnswerConflict = errors.New("answer request ID reused with different answer")

// AnswerRecorder supports retries scoped to (userID, requestID). Both writes must
// check the receipt in the same transaction as the history entry, even after
// AnswerRecorded returns false. A matching retry succeeds without a second
// write. A different fingerprint for the same ID returns ErrAnswerConflict. An empty ID
// skips the receipt and still records history. For a fresh submission, both
// writes must check prev in the transaction and roll back with ErrStaleProgress
// if the card changed or its existence differs from isNew.
type AnswerRecorder interface {
	AnswerRecorded(ctx context.Context, userID int64, requestID, fingerprint string) (bool, error)

	// RecordAnswerOnce commits the new card, history and receipt together.
	RecordAnswerOnce(ctx context.Context, prev, next Progress, correct bool, mode InputMode, isNew bool, requestID, fingerprint string) error

	// RecordPractice commits history and the receipt without changing the card.
	RecordPractice(ctx context.Context, prev Progress, mode InputMode, now time.Time, requestID, fingerprint string) error
}
