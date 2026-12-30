package practice

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Store is everything the pages of a study app ask of a store. The one in core/sqlite has it all.
type Store interface {
	study.SchedulerStore
	study.DailyPlanStore
	study.MarkStore
	study.AnswerHistory
	study.ProgressReports
	study.RestStore

	RecallReport(ctx context.Context, userID int64, now time.Time) (study.RecallReport, error)

	LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error)

	IntroducedToday(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]struct{}, error)

	LearnedAt(ctx context.Context, userID int64, kind study.ItemKind) (map[string]time.Time, error)

	ActivityDays(ctx context.Context, userID int64) ([]string, error)

	ResetKind(ctx context.Context, userID int64, kind study.ItemKind) error

	DeleteGuestProgressBefore(ctx context.Context, before time.Time) error
}
