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

type fakeCardStore struct {
	rows map[progressKey]study.Progress
}

func newFakeCardStore() *fakeCardStore {
	return &fakeCardStore{rows: make(map[progressKey]study.Progress)}
}

func (f *fakeCardStore) Get(_ context.Context, userID int64, kind study.ItemKind, direction, itemKey string) (study.Progress, bool, error) {
	p, ok := f.rows[progressKey{userID, kind, itemKey, direction}]
	return p, ok, nil
}

func (f *fakeCardStore) Upsert(_ context.Context, p study.Progress) error {
	f.rows[progressKey{p.UserID, p.ItemKind, p.ItemKey, p.Direction}] = p
	return nil
}

func (f *fakeCardStore) RecordActivityDay(context.Context, int64, time.Time) error {
	return nil
}

func TestAnswerWithRequestIDRequiresAtomicRecording(t *testing.T) {
	repo := newFakeCardStore()
	card := study.Progress{UserID: 1, ItemKind: "sentence", Direction: "forward", ItemKey: "sample"}
	err := recordAnswer(t.Context(), repo, card, false, study.InputChoice, time.Now(), study.AnswerAttempt{ID: "retry"})
	if !errors.Is(err, errors.ErrUnsupported) || len(repo.rows) != 0 {
		t.Fatalf("unsupported request changed progress or returned the wrong error: rows=%v err=%v", repo.rows, err)
	}
}

// Regression pin: rows once keyed without direction, so a miss in one direction
// reset the memory built up in another. Directions must advance independently.
func TestRecordAnswerDirectionsAccumulateIndependently(t *testing.T) {
	repo := newFakeCardStore()
	card := study.Progress{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: "会う\tあう", Direction: string(domain.WordKanjiReading)}
	ctx := context.Background()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	itemKey := card.ItemKey

	for i := range 3 {
		if err := recordAnswer(ctx, repo, card, true, study.InputType, now, study.AnswerAttempt{}); err != nil {
			t.Fatalf("RecordAnswer(kanji_to_reading) call #%d failed: %v", i, err)
		}
		p, _, err := repo.Get(ctx, 1, domain.ItemVocab, string(domain.WordKanjiReading), itemKey)
		if err != nil {
			t.Fatal(err)
		}
		now = p.DueAt
	}
	card.Direction = string(domain.WordMeaningReading)
	if err := recordAnswer(ctx, repo, card, false, study.InputType, now, study.AnswerAttempt{}); err != nil {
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
