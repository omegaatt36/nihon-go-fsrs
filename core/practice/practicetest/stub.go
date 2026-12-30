// Package practicetest has a store for tests that returns what a test puts in it.
package practicetest

import (
	"context"
	"errors"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type StubProgressRepository struct {
	DueRows []study.Progress
	DueErr  error
	Seen    map[string]struct{}
	SeenErr error

	GetResult study.Progress
	GetOK     bool
	GetErr    error
	UpsertErr error
	Upserted  []study.Progress

	DueAcross       []study.Progress
	DueAcrossErr    error
	DueAcrossLimits []int

	LearnedIn    map[string]struct{}
	LearnedInErr error

	Touched           []study.Progress
	TouchedErr        error
	TouchedSinceCalls []time.Time

	Answers    []study.AnswerRecord
	AnswersErr error

	ActivityDayCalls []ActivityDayCall
	ActivityErr      error

	Marks      map[string]string
	MarksErr   error
	MarksCalls int

	Introduced      map[string]struct{}
	Plan            study.DailyPlan
	NoSlots         bool
	IntroducedCalls []string
}

type ActivityDayCall struct {
	UserID int64
	Day    time.Time
}

func (s *StubProgressRepository) Get(context.Context, int64, study.ItemKind, string, string) (study.Progress, bool, error) {
	return s.GetResult, s.GetOK, s.GetErr
}

func (s *StubProgressRepository) Upsert(_ context.Context, p study.Progress) error {
	s.Upserted = append(s.Upserted, p)
	return s.UpsertErr
}

func (s *StubProgressRepository) Due(context.Context, int64, study.ItemKind, string, time.Time, int) ([]study.Progress, error) {
	return s.DueRows, s.DueErr
}

func (s *StubProgressRepository) SeenKeys(context.Context, int64, study.ItemKind, string) (map[string]struct{}, error) {
	return s.Seen, s.SeenErr
}

func (s *StubProgressRepository) Stats(context.Context, int64, study.ItemKind, time.Time) (study.ProgressStats, error) {
	return study.ProgressStats{}, nil
}

func (s *StubProgressRepository) MostMissed(context.Context, int64, study.ItemKind, int) ([]study.Progress, error) {
	return nil, nil
}

func (s *StubProgressRepository) LearnedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return nil, nil
}

func (s *StubProgressRepository) LearnedKeysIn(context.Context, int64, study.ItemKind, string) (map[string]struct{}, error) {
	return s.LearnedIn, s.LearnedInErr
}

func (s *StubProgressRepository) MissesSince(context.Context, int64, study.ItemKind, string, string, time.Time) ([]time.Time, error) {
	return nil, nil
}

func (s *StubProgressRepository) RestingCards(context.Context, int64, time.Time) ([]study.Progress, error) {
	return nil, nil
}

func (s *StubProgressRepository) EndRest(context.Context, int64, study.ItemKind, string, string, time.Time) (bool, error) {
	return false, nil
}

func (s *StubProgressRepository) TouchedSince(_ context.Context, _ int64, since time.Time) ([]study.Progress, error) {
	s.TouchedSinceCalls = append(s.TouchedSinceCalls, since)
	return s.Touched, s.TouchedErr
}

func (s *StubProgressRepository) AnswersSince(context.Context, int64, time.Time) ([]study.AnswerRecord, error) {
	return s.Answers, s.AnswersErr
}

func (s *StubProgressRepository) DueAcrossKinds(_ context.Context, _ int64, _ time.Time, limit int) ([]study.Progress, error) {
	s.DueAcrossLimits = append(s.DueAcrossLimits, limit)
	return s.DueAcross, s.DueAcrossErr
}

func (s *StubProgressRepository) RecordActivityDay(_ context.Context, userID int64, day time.Time) error {
	s.ActivityDayCalls = append(s.ActivityDayCalls, ActivityDayCall{UserID: userID, Day: day})
	return s.ActivityErr
}

func (s *StubProgressRepository) Streak(context.Context, int64, time.Time) (int, error) {
	return 0, nil
}

func (s *StubProgressRepository) Forecast(context.Context, int64, time.Time, int) ([]study.ForecastDay, error) {
	return nil, nil
}

func (s *StubProgressRepository) RecallReport(context.Context, int64, time.Time) (study.RecallReport, error) {
	return study.RecallReport{}, nil
}

func (s *StubProgressRepository) LearnedAt(context.Context, int64, study.ItemKind) (map[string]time.Time, error) {
	return nil, nil
}

func (s *StubProgressRepository) ActivityDays(context.Context, int64) ([]string, error) {
	return nil, nil
}

func (s *StubProgressRepository) ResetKind(context.Context, int64, study.ItemKind) error {
	return nil
}

func (s *StubProgressRepository) DeleteGuestProgressBefore(context.Context, time.Time) error {
	return nil
}

func (s *StubProgressRepository) DailyPlan(context.Context, int64, time.Time) (study.DailyPlan, error) {
	return s.Plan, nil
}

func (s *StubProgressRepository) SaveDailyPlan(context.Context, int64, study.DailyPlan) error {
	return nil
}

func (s *StubProgressRepository) AllowMoreToday(context.Context, int64, int, time.Time) error {
	return nil
}

func (s *StubProgressRepository) InitializeDailyPlan(context.Context, int64, string) error {
	return nil
}

func (s *StubProgressRepository) IntroduceItem(_ context.Context, _ int64, _ study.ItemKind, key string, _ time.Time) (bool, error) {
	if s.NoSlots {
		return false, nil
	}
	s.IntroducedCalls = append(s.IntroducedCalls, key)
	return true, nil
}

func (s *StubProgressRepository) IntroducedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return s.Introduced, nil
}

func (s *StubProgressRepository) IntroducedToday(context.Context, int64, study.ItemKind, time.Time) (map[string]struct{}, error) {
	return nil, nil
}

func (s *StubProgressRepository) Mark(context.Context, int64, string, string) error {
	return errors.New("StubProgressRepository: Mark not implemented")
}

func (s *StubProgressRepository) Unmark(context.Context, int64, string) error {
	return errors.New("StubProgressRepository: Unmark not implemented")
}

func (s *StubProgressRepository) MarksFor(context.Context, int64) (map[string]string, error) {
	s.MarksCalls++
	return s.Marks, s.MarksErr
}

func (s *StubProgressRepository) ApplyMarkWithResets(context.Context, int64, string, string, []study.Progress) error {
	return errors.New("StubProgressRepository: ApplyMarkWithResets not implemented")
}

func (s *StubProgressRepository) RetrievabilityFor(context.Context, int64, study.ItemKind, time.Time) (map[string]float64, error) {
	return nil, nil
}

func (s *StubProgressRepository) ItemProgress(context.Context, int64, study.ItemKind, string) ([]study.Progress, error) {
	return nil, nil
}
