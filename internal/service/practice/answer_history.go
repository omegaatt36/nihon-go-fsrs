package practice

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type answerHistoryRepository interface {
	AnswersSince(ctx context.Context, userID int64, since time.Time) ([]domain.AnswerRecord, error)
}

// AnswersSince exposes the append-only answer history when the repository
// supports it. A repository without history yields no rows.
func (s *Scheduler) AnswersSince(ctx context.Context, userID int64, since time.Time) ([]domain.AnswerRecord, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	repo, ok := s.repo.(answerHistoryRepository)
	if !ok {
		return nil, nil
	}
	return repo.AnswersSince(ctx, userID, since)
}

// DailyAnswers counts answers over the last days learner-local calendar days,
// oldest first, including days with no answers.
func (s *Scheduler) DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]domain.DailyAnswerCount, error) {
	if days <= 0 {
		return nil, nil
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(days - 1))
	answers, err := s.AnswersSince(ctx, userID, start)
	if err != nil {
		return nil, err
	}

	out := make([]domain.DailyAnswerCount, days)
	index := make(map[string]int, days)
	for i := range days {
		day := start.AddDate(0, 0, i)
		out[i].Day = day.Format(time.DateOnly)
		index[out[i].Day] = i
	}
	for _, answer := range answers {
		day := answer.AnsweredAt.In(now.Location()).Format(time.DateOnly)
		i, ok := index[day]
		if !ok {
			continue
		}
		out[i].Total++
		if answer.Correct {
			out[i].Correct++
		}
	}
	return out, nil
}
