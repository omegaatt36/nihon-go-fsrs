package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestResetKindErasesOnlyThatDrillForThatLearner(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

	answer := func(userID int64, kind study.ItemKind, key string) {
		t.Helper()
		prev := study.Progress{UserID: userID, ItemKind: kind, ItemKey: key, Direction: "d"}
		next, err := study.Advance(prev, true, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.RecordAnswerOnce(ctx, prev, next, true, study.InputChoice, true, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	answer(1, itemVerb, "食べる")
	answer(1, itemKana, "あ")
	answer(2, itemVerb, "食べる")
	if err := s.SaveDailyPlan(ctx, 1, study.DailyPlan{NewLimit: 5, Timezone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.IntroduceItem(ctx, 1, itemVerb, "見る", now); err != nil || !ok {
		t.Fatalf("IntroduceItem = %v, %v, want true", ok, err)
	}

	if err := s.ResetKind(ctx, 1, itemVerb); err != nil {
		t.Fatalf("ResetKind: %v", err)
	}

	rows := func(table string, userID int64, kind study.ItemKind) int {
		t.Helper()
		var n int
		if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE user_id=? AND item_kind=?`, userID, string(kind)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, table := range []string{"progress", "daily_plan_introductions", "answer_history"} {
		if n := rows(table, 1, itemVerb); n != 0 {
			t.Errorf("%s still holds %d verb rows for the reset learner", table, n)
		}
	}
	if n := rows("progress", 1, itemKana); n != 1 {
		t.Errorf("reset verb touched kana progress: %d rows, want 1", n)
	}
	if n := rows("answer_history", 1, itemKana); n != 1 {
		t.Errorf("reset verb touched kana history: %d rows, want 1", n)
	}
	if n := rows("progress", 2, itemVerb); n != 1 {
		t.Errorf("reset touched another learner's verb progress: %d rows, want 1", n)
	}
}

func TestResetKindClearsATableOfTheApp(t *testing.T) {
	ctx := t.Context()
	s := openTestStore(t)
	if _, err := s.DB().ExecContext(ctx, `CREATE TABLE app_notes (user_id INTEGER NOT NULL, note TEXT NOT NULL);
		INSERT INTO app_notes VALUES (1, 'a'), (1, 'b'), (2, 'c')`); err != nil {
		t.Fatal(err)
	}
	s.ClearOnReset(itemVerb, "app_notes")
	for _, tt := range []struct {
		kind study.ItemKind
		left int
	}{{itemKana, 3}, {itemVerb, 1}} {
		if err := s.ResetKind(ctx, 1, tt.kind); err != nil {
			t.Fatal(err)
		}
		if n := count(t, s.DB(), "app_notes"); n != tt.left {
			t.Errorf("%d notes left after resetting %s, want %d", n, tt.kind, tt.left)
		}
	}
}
