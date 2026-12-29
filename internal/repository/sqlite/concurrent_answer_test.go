package sqlite

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type pausedCardRead struct {
	*Store
	paused atomic.Bool
	read   chan struct{}
	resume chan struct{}
}

func (s *pausedCardRead) Get(ctx context.Context, userID int64, kind study.ItemKind, direction, key string) (study.Progress, bool, error) {
	p, found, err := s.Store.Get(ctx, userID, kind, direction, key)
	if s.paused.CompareAndSwap(false, true) {
		close(s.read)
		select {
		case <-s.resume:
		case <-ctx.Done():
			return study.Progress{}, false, ctx.Err()
		}
	}
	return p, found, err
}

func TestConcurrentAnswers(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		firstID, secondID      string
		correct, existing      bool
		wantHistory, wantWrong int
	}{
		{"two new misses", "a", "b", false, false, 2, 2},
		{"existing card", "a", "b", false, true, 2, 3},
		{"without receipts", "", "", false, false, 2, 2},
		{"duplicate", "a", "a", false, false, 1, 1},
		{"correct after miss is early practice", "a", "b", true, false, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			db := openTestStore(t)
			now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
			card := study.Progress{UserID: 1, ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ"}
			if tc.existing {
				var err error
				card, err = study.Advance(card, false, now.Add(-time.Hour))
				if err != nil {
					t.Fatal(err)
				}
				if err := db.Upsert(ctx, card); err != nil {
					t.Fatal(err)
				}
			}
			store := &pausedCardRead{Store: db, read: make(chan struct{}), resume: make(chan struct{})}
			scheduler := practice.NewScheduler(store, jpquiz.Policy())
			answer := func(id string, correct bool, at time.Time) error {
				return scheduler.RecordAnswer(ctx, 1, domain.ItemKana, "forward", "あ", correct, study.InputChoice, at, study.AnswerAttempt{ID: id})
			}
			done := make(chan error, 1)
			go func() { done <- answer(tc.secondID, tc.correct, now.Add(-time.Second)) }()
			select {
			case <-store.read:
			case err := <-done:
				t.Fatalf("answer returned before reading card: %v", err)
			}
			if err := answer(tc.firstID, false, now); err != nil {
				t.Fatal(err)
			}
			close(store.resume)
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			got, ok, err := db.Get(ctx, 1, domain.ItemKana, "forward", "あ")
			if err != nil || !ok || got.Wrong != tc.wantWrong || got.Correct != 0 {
				t.Fatalf("card = %+v, found=%v err=%v, want %d misses and no scheduled hits", got, ok, err, tc.wantWrong)
			}
			if !got.LastSeen.Equal(now) || !got.DueAt.Equal(now.Add(time.Minute)) {
				t.Fatalf("delayed submission moved the schedule: last=%v due=%v", got.LastSeen, got.DueAt)
			}
			history, err := db.AnswersSince(ctx, 1, now)
			if err != nil || len(history) != tc.wantHistory {
				t.Fatalf("history = %+v, err=%v", history, err)
			}
			if history[0].IsNew == tc.existing || len(history) > 1 && (history[1].IsNew || history[1].Correct != tc.correct) {
				t.Fatalf("unexpected history: %+v", history)
			}
		})
	}
}
