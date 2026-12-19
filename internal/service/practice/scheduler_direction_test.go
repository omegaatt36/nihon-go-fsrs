package practice

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type progressKey struct {
	userID    int64
	kind      study.ItemKind
	itemKey   string
	direction string
}

// Stateful double with the read-your-writes behavior a canned stub cannot
// provide. Unimplemented methods fail loudly instead of returning fake zeros.
type fakeProgressRepository struct {
	rows map[progressKey]study.Progress
}

func newFakeProgressRepository() *fakeProgressRepository {
	return &fakeProgressRepository{rows: make(map[progressKey]study.Progress)}
}

func (f *fakeProgressRepository) Get(_ context.Context, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	p, ok := f.rows[progressKey{userID, kind, itemKey, direction}]
	return p, ok, nil
}

func (f *fakeProgressRepository) Upsert(_ context.Context, p study.Progress) error {
	f.rows[progressKey{p.UserID, p.ItemKind, p.ItemKey, p.Direction}] = p
	return nil
}

func (f *fakeProgressRepository) Due(context.Context, int64, study.ItemKind, string, time.Time, int) ([]study.Progress, error) {
	return nil, errors.New("fakeProgressRepository: Due not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) SeenKeys(context.Context, int64, study.ItemKind, string) (map[string]struct{}, error) {
	return nil, errors.New("fakeProgressRepository: SeenKeys not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) Stats(context.Context, int64, study.ItemKind, time.Time) (study.ProgressStats, error) {
	return study.ProgressStats{}, errors.New("fakeProgressRepository: Stats not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) MostMissed(context.Context, int64, study.ItemKind, int) ([]study.Progress, error) {
	return nil, errors.New("fakeProgressRepository: MostMissed not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) LearnedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return nil, errors.New("fakeProgressRepository: LearnedKeys not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) RetrievabilityFor(context.Context, int64, study.ItemKind, time.Time) (map[string]float64, error) {
	return nil, errors.New("fakeProgressRepository: RetrievabilityFor not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) ItemProgress(context.Context, int64, study.ItemKind, string) ([]study.Progress, error) {
	return nil, errors.New("fakeProgressRepository: ItemProgress not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) DueCounts(context.Context, int64, time.Time) (map[study.ItemKind]int, error) {
	return nil, errors.New("fakeProgressRepository: DueCounts not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) DueAcrossKinds(context.Context, int64, time.Time, int) ([]study.Progress, error) {
	return nil, errors.New("fakeProgressRepository: DueAcrossKinds not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) TouchedSince(context.Context, int64, time.Time) ([]study.Progress, error) {
	return nil, errors.New("fakeProgressRepository: TouchedSince not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) RecordActivityDay(context.Context, int64, time.Time) error {
	return nil
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (f *fakeProgressRepository) Streak(context.Context, int64, time.Time) (int, error) {
	return 0, errors.New("fakeProgressRepository: Streak not implemented — not exercised by the direction-isolation test")
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (f *fakeProgressRepository) Forecast(context.Context, int64, time.Time, int) ([]study.ForecastDay, error) {
	return nil, errors.New("fakeProgressRepository: Forecast not implemented — not exercised by the direction-isolation test")
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (f *fakeProgressRepository) DailyPlan(context.Context, int64, time.Time) (study.DailyPlan, error) {
	return study.DailyPlan{}, nil
}

func (f *fakeProgressRepository) SaveDailyPlan(context.Context, int64, study.DailyPlan) error {
	return nil
}

func (f *fakeProgressRepository) InitializeDailyPlan(context.Context, int64, string) error {
	return nil
}

func (f *fakeProgressRepository) IntroduceItem(context.Context, int64, study.ItemKind, string, time.Time) (bool, error) {
	return true, nil
}

func (f *fakeProgressRepository) IntroducedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return nil, nil
}

func (f *fakeProgressRepository) ResetKind(context.Context, int64, study.ItemKind) error {
	return nil
}

func (f *fakeProgressRepository) DeleteGuestProgressBefore(context.Context, time.Time) error {
	return nil
}

func (f *fakeProgressRepository) Mark(context.Context, int64, string, string) error {
	return errors.New("fakeProgressRepository: Mark not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) Unmark(context.Context, int64, string) error {
	return errors.New("fakeProgressRepository: Unmark not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) MarksFor(context.Context, int64) (map[string]string, error) {
	return nil, errors.New("fakeProgressRepository: MarksFor not implemented — not exercised by the direction-isolation test")
}

func (f *fakeProgressRepository) ApplyMarkWithResets(context.Context, int64, string, string, []study.Progress) error {
	return errors.New("fakeProgressRepository: ApplyMarkWithResets not implemented — not exercised by the direction-isolation test")
}

var _ study.ProgressRepository = (*fakeProgressRepository)(nil)

// Regression pin: rows once keyed without direction, so a miss in one direction
// reset the memory built up in another. Directions must advance independently.
func TestRecordAnswerDirectionsAccumulateIndependently(t *testing.T) {
	repo := newFakeProgressRepository()
	s := NewScheduler(repo)
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const itemKey = "会う\tあう"

	for i := range 3 {
		if err := s.RecordAnswer(ctx, 1, domain.ItemVocab, string(domain.WordKanjiReading), itemKey, true, study.InputType, now); err != nil {
			t.Fatalf("RecordAnswer(kanji_to_reading) call #%d failed: %v", i, err)
		}
		p, _, err := repo.Get(ctx, 1, domain.ItemVocab, string(domain.WordKanjiReading), itemKey)
		if err != nil {
			t.Fatal(err)
		}
		now = p.DueAt
	}
	if err := s.RecordAnswer(ctx, 1, domain.ItemVocab, string(domain.WordMeaningReading), itemKey, false, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer(meaning_to_reading) failed: %v", err)
	}

	kanjiToReading, ok, err := repo.Get(ctx, 1, domain.ItemVocab, string(domain.WordKanjiReading), itemKey)
	if err != nil || !ok {
		t.Fatalf("Get(kanji_to_reading) = ok=%v err=%v, want a row", ok, err)
	}
	if kanjiToReading.State != fsrs.Review {
		t.Errorf("kanji_to_reading State = %v, want Review (three correct answers in a row, unaffected by the other direction's miss)", kanjiToReading.State)
	}
	if kanjiToReading.Correct != 3 || kanjiToReading.Wrong != 0 {
		t.Errorf("kanji_to_reading Correct/Wrong = %d/%d, want 3/0 — meaning_to_reading's wrong answer must not leak into this direction's counters", kanjiToReading.Correct, kanjiToReading.Wrong)
	}

	meaningToReading, ok, err := repo.Get(ctx, 1, domain.ItemVocab, string(domain.WordMeaningReading), itemKey)
	if err != nil || !ok {
		t.Fatalf("Get(meaning_to_reading) = ok=%v err=%v, want a row", ok, err)
	}
	if meaningToReading.State != fsrs.Learning {
		t.Errorf("meaning_to_reading State = %v, want Learning (a wrong answer on a new item stays in the first learning step, per domain.Advance) — unaffected by kanji_to_reading's streak", meaningToReading.State)
	}
	if meaningToReading.Correct != 0 || meaningToReading.Wrong != 1 {
		t.Errorf("meaning_to_reading Correct/Wrong = %d/%d, want 0/1 — kanji_to_reading's three correct answers must not leak into this direction's counters", meaningToReading.Correct, meaningToReading.Wrong)
	}
}
