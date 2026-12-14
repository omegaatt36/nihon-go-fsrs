package practice

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// DailyPlan returns the learner's plan; ok=false without a repository.
func (s *Scheduler) DailyPlan(ctx context.Context, userID int64, now time.Time) (domain.DailyPlan, bool, error) {
	if s == nil || s.repo == nil {
		return domain.DailyPlan{}, false, nil
	}
	p, err := s.repo.DailyPlan(ctx, userID, now)
	return p, true, err
}

func (s *Scheduler) SaveDailyPlan(ctx context.Context, userID int64, p domain.DailyPlan) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: daily plan write without repository")
	}
	return s.repo.SaveDailyPlan(ctx, userID, p)
}

func (s *Scheduler) InitializeDailyPlan(ctx context.Context, userID int64, timezone string) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.InitializeDailyPlan(ctx, userID, timezone)
}
