package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestAnswersSinceReturnsScopedHistory(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	early := time.Date(2026, 1, 10, 9, 0, 0, 0, time.UTC)
	late := early.Add(2 * time.Hour)

	first := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", LastSeen: early, DueAt: early}
	firstNext := first
	firstNext.Correct = 1
	if err := s.RecordAnswerOnce(ctx, first, firstNext, true, study.InputChoice, true, "", ""); err != nil {
		t.Fatal(err)
	}
	second := firstNext
	second.LastSeen = late
	second.Wrong = 1
	if err := s.RecordAnswerOnce(ctx, firstNext, second, false, study.InputType, false, "", ""); err != nil {
		t.Fatal(err)
	}

	rows, err := s.AnswersSince(ctx, 1, early)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("AnswersSince = %+v, want two rows", rows)
	}
	if !rows[0].Correct || rows[0].InputMode != study.InputChoice || !rows[0].IsNew {
		t.Errorf("first row = %+v, want correct/choice/new", rows[0])
	}
	if rows[1].Correct || rows[1].InputMode != study.InputType || rows[1].IsNew {
		t.Errorf("second row = %+v, want wrong/type/not-new", rows[1])
	}
	if !rows[0].PreviousAt.IsZero() || !rows[1].PreviousAt.Equal(early) {
		t.Errorf("previous answers = %v, %v; want none for the new card, then the first answer", rows[0].PreviousAt, rows[1].PreviousAt)
	}

	if rows, err := s.AnswersSince(ctx, 1, late.Add(time.Second)); err != nil || len(rows) != 0 {
		t.Errorf("AnswersSince after cutoff = %+v, %v; want none", rows, err)
	}
	if rows, err := s.AnswersSince(ctx, 2, early); err != nil || len(rows) != 0 {
		t.Errorf("AnswersSince for another user = %+v, %v; want none", rows, err)
	}
}

func TestAnswerReceiptIsAtomicAndUserScoped(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Now()
	p := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "forward", LastSeen: now, DueAt: now}
	next := p
	next.Wrong = 1
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER fail_answer BEFORE INSERT ON answer_history BEGIN SELECT RAISE(ABORT, 'failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAnswerOnce(ctx, p, next, false, study.InputChoice, true, "attempt", "answer"); err == nil {
		t.Fatal("expected transaction failure")
	}
	if found, err := s.AnswerRecorded(ctx, 1, "attempt", "answer"); err != nil || found {
		t.Fatalf("failed receipt survived: %v, %v", found, err)
	}
	if _, found, err := s.Get(ctx, 1, domain.ItemKana, "forward", "あ"); err != nil || found {
		t.Fatalf("failed progress survived: %v, %v", found, err)
	}
	if _, err := s.db.ExecContext(ctx, `DROP TRIGGER fail_answer`); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAnswerOnce(ctx, p, next, false, study.InputChoice, true, "attempt", "answer"); err != nil {
		t.Fatal(err)
	}
	next.Wrong = 2
	if err := s.RecordAnswerOnce(ctx, p, next, false, study.InputChoice, false, "attempt", "answer"); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.Get(ctx, 1, domain.ItemKana, "forward", "あ")
	if err != nil || got.Wrong != 1 {
		t.Fatalf("replay changed progress: %+v, %v", got, err)
	}
	rows, err := s.AnswersSince(ctx, 1, now.Add(-time.Second))
	if err != nil || len(rows) != 1 {
		t.Fatalf("replay changed history: %+v, %v", rows, err)
	}
	if _, err := s.AnswerRecorded(ctx, 1, "attempt", "different answer"); !errors.Is(err, study.ErrAnswerConflict) {
		t.Fatalf("conflicting receipt lookup: %v", err)
	}
	if err := s.RecordAnswerOnce(ctx, p, next, false, study.InputChoice, false, "attempt", "different answer"); !errors.Is(err, study.ErrAnswerConflict) {
		t.Fatalf("conflicting receipt write: %v", err)
	}
	if found, err := s.AnswerRecorded(ctx, 2, "attempt", "answer"); err != nil || found {
		t.Fatalf("receipt leaked across users: %v, %v", found, err)
	}
}

func TestRecallBaselineIncludesExtraPractice(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	prev := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "forward", LastSeen: now.Add(-25 * time.Hour), DueAt: now}
	if err := s.Upsert(ctx, prev); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordPractice(ctx, prev, study.InputChoice, now.Add(-time.Minute), "extra", "extra"); err != nil {
		t.Fatal(err)
	}
	next := prev
	next.LastSeen = now
	next.Correct = 1
	if err := s.RecordAnswerOnce(ctx, prev, next, true, study.InputChoice, false, "", ""); err != nil {
		t.Fatal(err)
	}
	report, err := s.RecallReport(ctx, 1, now)
	if err != nil || report.NextDay.Total != 0 || report.ThreeDays.Total != 0 {
		t.Fatalf("one-minute recall counted as delayed recall: %+v, %v", report, err)
	}
}

func TestAnswerHistoryRecallAndIsolation(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	p := study.Progress{UserID: 1, ItemKind: domain.ItemKana, ItemKey: "あ", LastSeen: now.Add(-25 * time.Hour), DueAt: now}
	next := p
	next.LastSeen = now
	next.Correct = 1
	if err := s.Upsert(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordAnswerOnce(ctx, p, next, true, study.InputType, false, "", ""); err != nil {
		t.Fatal(err)
	}
	report, err := s.RecallReport(ctx, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if report.NextDay.Total != 1 || report.NextDay.Correct != 1 || report.ThreeDays.Total != 0 {
		t.Fatalf("unexpected report: %+v", report)
	}
	other, err := s.RecallReport(ctx, 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if other.NextDay.Total != 0 {
		t.Fatalf("other user: %+v", other)
	}
}

func TestRecallReportSplitsUnaidedRecallAndCountsRetention(t *testing.T) {
	s := openTestStore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	review := func(key string, at time.Time, gap time.Duration, correct bool, mode study.InputMode) {
		t.Helper()
		prev := study.Progress{UserID: 1, ItemKind: domain.ItemVocab, ItemKey: key, Direction: "kanji_to_reading", LastSeen: at.Add(-gap), DueAt: at}
		if err := s.Upsert(ctx, prev); err != nil {
			t.Fatal(err)
		}
		next := prev
		next.LastSeen = at
		if err := s.RecordAnswerOnce(ctx, prev, next, correct, mode, false, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	day := 24 * time.Hour
	review("typed-next-day", now.Add(-time.Hour), 25*time.Hour, true, study.InputType)
	review("chosen-next-day", now.Add(-time.Hour), 25*time.Hour, false, study.InputChoice)
	review("spoken-three-days", now.Add(-2*time.Hour), 4*day, false, study.InputSpoken)
	review("two-weeks-ago", now.Add(-14*day), 2*day, true, study.InputType)
	review("two-months-ago", now.Add(-60*day), 2*day, true, study.InputType)

	got, err := s.RecallReport(ctx, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	want := study.RecallReport{
		NextDay:          study.RecallCount{Correct: 1, Total: 2},
		ThreeDays:        study.RecallCount{Correct: 0, Total: 1},
		UnaidedNextDay:   study.RecallCount{Correct: 1, Total: 1},
		UnaidedThreeDays: study.RecallCount{Correct: 0, Total: 1},
		Retention:        study.RecallCount{Correct: 2, Total: 4},
	}
	if got != want {
		t.Fatalf("report = %+v, want %+v", got, want)
	}
}
