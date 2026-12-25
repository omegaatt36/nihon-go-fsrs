package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// Two answers on the same learner-local day through the
// real RecordAnswer path must leave exactly one activity row, so the streak
// never inflates on busy days.
func TestRecordAnswerSameDayTwiceSingleActivityRow(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)

	// Without a plan the learner's days follow the computer's zone, where these
	// two times can be different dates.
	if err := s.InitializeDailyPlan(ctx, 7, "UTC"); err != nil {
		t.Fatalf("InitializeDailyPlan failed: %v", err)
	}
	sched := practice.NewScheduler(s)
	morning := time.Date(2026, 8, 29, 8, 0, 0, 0, time.UTC)
	evening := morning.Add(11 * time.Hour)

	for _, now := range []time.Time{morning, evening} {
		if err := sched.RecordAnswer(ctx, 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
			t.Fatalf("RecordAnswer failed: %v", err)
		}
	}

	days, err := s.ActivityDays(ctx, 7)
	if err != nil {
		t.Fatalf("ActivityDays failed: %v", err)
	}
	if len(days) != 1 || days[0] != "2026-08-29" {
		t.Errorf("ActivityDays = %v, want [2026-08-29] (one row, same local calendar day)", days)
	}
}
