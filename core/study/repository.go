package study

import (
	"context"
	"errors"
	"time"
)

type CardStore interface {
	Get(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string) (p Progress, ok bool, err error)

	Upsert(ctx context.Context, p Progress) error

	RecordActivityDay(ctx context.Context, userID int64, day time.Time) error
}

type QueueReader interface {
	Due(ctx context.Context, userID int64, kind ItemKind, direction string, now time.Time, limit int) ([]Progress, error)

	SeenKeys(ctx context.Context, userID int64, kind ItemKind, direction string) (map[string]struct{}, error)

	DueAcrossKinds(ctx context.Context, userID int64, now time.Time, limit int) ([]Progress, error)
}

type ProgressReports interface {
	Stats(ctx context.Context, userID int64, kind ItemKind, now time.Time) (ProgressStats, error)

	LearnedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)

	RetrievabilityFor(ctx context.Context, userID int64, kind ItemKind, now time.Time) (map[string]float64, error)

	ItemProgress(ctx context.Context, userID int64, kind ItemKind, itemKey string) ([]Progress, error)

	MostMissed(ctx context.Context, userID int64, kind ItemKind, limit int) ([]Progress, error)

	TouchedSince(ctx context.Context, userID int64, since time.Time) ([]Progress, error)

	Streak(ctx context.Context, userID int64, now time.Time) (int, error)
}

type MarkReader interface {
	MarksFor(ctx context.Context, userID int64) (map[string]string, error)
}

type MarkStore interface {
	MarkReader

	Mark(ctx context.Context, userID int64, itemKey, mark string) error

	Unmark(ctx context.Context, userID int64, itemKey string) error

	ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []Progress) error
}

type NewItemStore interface {
	DailyPlan(ctx context.Context, userID int64, now time.Time) (DailyPlan, error)

	IntroduceItem(ctx context.Context, userID int64, kind ItemKind, itemKey string, now time.Time) (ok bool, err error)

	IntroducedKeys(ctx context.Context, userID int64, kind ItemKind) (map[string]struct{}, error)
}

type DailyPlanStore interface {
	NewItemStore

	SaveDailyPlan(ctx context.Context, userID int64, p DailyPlan) error

	AllowMoreToday(ctx context.Context, userID int64, count int, now time.Time) error

	InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error
}

type AnswerHistory interface {
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]AnswerRecord, error)
}

type RestStore interface {
	MissesSince(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, since time.Time) ([]time.Time, error)

	RestingCards(ctx context.Context, userID int64, now time.Time) ([]Progress, error)

	EndRest(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, now time.Time) (bool, error)
}

var ErrStaleProgress = errors.New("card changed during answer")

var ErrAnswerConflict = errors.New("answer request ID reused with different answer")

type AnswerRecorder interface {
	AnswerRecorded(ctx context.Context, userID int64, requestID, fingerprint string) (bool, error)

	RecordAnswerOnce(ctx context.Context, prev, next Progress, correct bool, mode InputMode, isNew bool, requestID, fingerprint string) error

	RecordPractice(ctx context.Context, prev Progress, mode InputMode, now time.Time, requestID, fingerprint string) error
}
