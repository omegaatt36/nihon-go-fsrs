package practice

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// DailyPlan returns the learner's plan; ok=false without a repository.
func (s *Scheduler) DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, bool, error) {
	if s == nil || s.repo == nil {
		return study.DailyPlan{}, false, nil
	}
	p, err := s.repo.DailyPlan(ctx, userID, now)
	return p, true, err
}

func (s *Scheduler) SaveDailyPlan(ctx context.Context, userID int64, p study.DailyPlan) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: daily plan write without repository")
	}
	return s.repo.SaveDailyPlan(ctx, userID, p)
}

func (s *Scheduler) AllowMoreToday(ctx context.Context, userID int64, count int, now time.Time) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: daily plan write without repository")
	}
	return s.repo.AllowMoreToday(ctx, userID, count, now)
}

func (s *Scheduler) InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.InitializeDailyPlan(ctx, userID, timezone)
}
