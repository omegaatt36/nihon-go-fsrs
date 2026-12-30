package practice

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

var _ ProgressRepository = (*testutil.StubProgressRepository)(nil)

func TestRecordAnswerNewItemStartsLearning(t *testing.T) {
	repo := &testutil.StubProgressRepository{GetOK: false}
	s := NewScheduler(repo, drill.CoursePolicy())
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.Upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.Upserted))
	}
	got := repo.Upserted[0]
	if got.UserID != 7 || got.ItemKind != domain.ItemKana || got.ItemKey != "あ" || got.State != fsrs.Learning || got.Correct != 1 {
		t.Errorf("upserted = %+v, want UserID=7 ItemKind=kana ItemKey=あ State=Learning Correct=1", got)
	}
}

func TestRecordAnswerExistingItemAdvances(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &testutil.StubProgressRepository{
		GetOK: true,
		GetResult: study.Progress{
			UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ",
			State: fsrs.Review, Stability: 5, Difficulty: 5, LastSeen: now.AddDate(0, 0, -5), Correct: 1,
		},
	}
	s := NewScheduler(repo, drill.CoursePolicy())

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", false, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	got := repo.Upserted[0]
	if got.State != fsrs.Relearning || got.Wrong != 1 || got.Correct != 1 {
		t.Errorf("upserted = %+v, want State=Relearning (wrong answer lapses) Wrong=1 Correct=1 (unchanged)", got)
	}
}

func TestRecordAnswerNilSchedulerNoOp(t *testing.T) {
	var s *Scheduler
	if err := s.RecordAnswer(context.Background(), 1, domain.ItemKana, "forward", "あ", true, study.InputType, time.Now()); err != nil {
		t.Errorf("RecordAnswer on nil scheduler = %v, want nil (no-op)", err)
	}
}

func TestRecordAnswerEarlyCorrectDoesNotAdvanceLearning(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	first, err := study.Advance(study.Progress{UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "forward"}, true, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, state := range []fsrs.State{fsrs.Learning, fsrs.Relearning, fsrs.Review} {
		t.Run(state.String(), func(t *testing.T) {
			prev := first
			prev.State = state
			repo := &testutil.StubProgressRepository{GetOK: true, GetResult: prev}
			s := NewScheduler(repo, drill.CoursePolicy())
			if err := s.RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", true, study.InputChoice, now.Add(20*time.Second)); err != nil {
				t.Fatal(err)
			}
			if len(repo.Upserted) != 0 {
				t.Fatal("early correct answer changed scheduled progress")
			}
			if len(repo.ActivityDayCalls) != 1 {
				t.Fatal("extra practice did not record activity")
			}
			if err := s.RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", true, study.InputChoice, prev.DueAt); err != nil {
				t.Fatal(err)
			}
			if len(repo.Upserted) != 1 {
				t.Fatal("due answer was not recorded")
			}
		})
	}
}

func TestRecordAnswerEarlyMissStillSchedulesRelearning(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	repo := &testutil.StubProgressRepository{GetOK: true, GetResult: study.Progress{UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "forward", State: fsrs.Review, DueAt: now.Add(time.Hour), LastSeen: now.Add(-time.Hour), Stability: 5, Difficulty: 5}}
	if err := NewScheduler(repo, drill.CoursePolicy()).RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", false, study.InputChoice, now); err != nil {
		t.Fatal(err)
	}
	if len(repo.Upserted) != 1 || repo.Upserted[0].State != fsrs.Relearning {
		t.Fatal("early miss did not trigger relearning")
	}
}

func TestRecordAnswerGetError(t *testing.T) {
	repo := &testutil.StubProgressRepository{GetErr: errors.New("boom")}
	s := NewScheduler(repo, drill.CoursePolicy())
	if err := s.RecordAnswer(context.Background(), 1, domain.ItemKana, "forward", "あ", true, study.InputType, time.Now()); err == nil {
		t.Error("RecordAnswer: want error propagated from repo.Get")
	}
}

func TestRecordAnswerUpsertError(t *testing.T) {
	repo := &testutil.StubProgressRepository{UpsertErr: errors.New("boom")}
	s := NewScheduler(repo, drill.CoursePolicy())
	if err := s.RecordAnswer(context.Background(), 1, domain.ItemKana, "forward", "あ", true, study.InputType, time.Now()); err == nil {
		t.Error("RecordAnswer: want error propagated from repo.Upsert")
	}
}

func TestRecordAnswerRecordsActivityDay(t *testing.T) {
	repo := &testutil.StubProgressRepository{GetOK: false}
	s := NewScheduler(repo, drill.CoursePolicy())
	now := time.Date(2026, 1, 1, 13, 45, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.ActivityDayCalls) != 1 {
		t.Fatalf("RecordActivityDay called %d times, want 1", len(repo.ActivityDayCalls))
	}
	got := repo.ActivityDayCalls[0]
	if got.UserID != 7 {
		t.Errorf("RecordActivityDay userID = %d, want 7", got.UserID)
	}
	if !got.Day.Equal(now) {
		t.Errorf("RecordActivityDay day = %v, want %v (the answer time, formatted learner-locally by the repo)", got.Day, now)
	}
}

func TestRecordAnswerActivityDayErrorDoesNotFailAnswer(t *testing.T) {
	repo := &testutil.StubProgressRepository{GetOK: false, ActivityErr: errors.New("boom")}
	s := NewScheduler(repo, drill.CoursePolicy())
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer = %v, want nil despite activity-day error (best-effort)", err)
	}
	if len(repo.Upserted) != 1 {
		t.Errorf("Upsert called %d times, want 1 (scoring must still happen)", len(repo.Upserted))
	}
}

func TestNextKeyEmptyPoolReturnsEmptyWithoutPanic(t *testing.T) {
	s := NewScheduler(&testutil.StubProgressRepository{}, drill.CoursePolicy())
	if got := nextKey(t, s, domain.ItemKana, "forward", nil, time.Now()); got != "" {
		t.Errorf("NextKey(empty pool) = %q, want empty string", got)
	}
}

func TestNextKeyNilSchedulerFallsBackToRandom(t *testing.T) {
	var s *Scheduler
	keys := []string{"a", "b", "c"}
	got := nextKey(t, s, domain.ItemKana, "forward", keys, time.Now())
	if !slices.Contains(keys, got) {
		t.Errorf("NextKey(nil scheduler) = %q, want one of %v", got, keys)
	}
}

func TestNextKeyNilRepoFallsBackToRandom(t *testing.T) {
	s := NewScheduler(nil, drill.CoursePolicy())
	keys := []string{"a", "b", "c"}
	got := nextKey(t, s, domain.ItemKana, "forward", keys, time.Now())
	if !slices.Contains(keys, got) {
		t.Errorf("NextKey(nil repo) = %q, want one of %v", got, keys)
	}
}

func TestNextKeyHonorsSpentDailyPlan(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		seen map[string]struct{}
		want map[string]bool
	}{
		{"seen items only", map[string]struct{}{"a": {}}, map[string]bool{"a": true}},
		{"nothing seen", nil, map[string]bool{"": true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &testutil.StubProgressRepository{Seen: tt.seen, NoSlots: true}
			s := NewScheduler(repo, drill.CoursePolicy(), study.WithRand(rand.New(rand.NewPCG(5, 6))))
			for range 200 {
				if got := nextKey(t, s, domain.ItemCloze, "fill", []string{"a", "b", "c"}, now); !tt.want[got] {
					t.Fatalf("NextKey = %q, want one of %v", got, tt.want)
				}
			}
		})
	}
}

func nextKey(t *testing.T, s *Scheduler, kind study.ItemKind, direction string, keys []string, now time.Time) string {
	t.Helper()
	key, err := s.NextKey(t.Context(), 1, kind, direction, keys, now)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestNextKeyReturnsReadErrors(t *testing.T) {
	want := errors.New("boom")
	s := NewScheduler(&testutil.StubProgressRepository{SeenErr: want}, drill.CoursePolicy())
	if got, err := s.NextKey(t.Context(), 1, domain.ItemKana, "forward", []string{"a", "b"}, time.Now()); got != "" || !errors.Is(err, want) {
		t.Errorf("NextKey = (%q, %v), want no key and the store's error", got, err)
	}
}

func TestNextKeyAllBranchesReachable(t *testing.T) {
	repo := &testutil.StubProgressRepository{
		DueRows: []study.Progress{{ItemKey: "due1"}},
		Seen:    map[string]struct{}{"due1": {}, "other1": {}, "other2": {}},
	}
	s := NewScheduler(repo, drill.CoursePolicy(), study.WithRand(rand.New(rand.NewPCG(1, 2))))
	allKeys := []string{"due1", "new1", "new2", "other1", "other2"}

	sawDue, sawNew, sawSeen := false, false, false
	for range 1000 {
		switch got := nextKey(t, s, domain.ItemKana, "forward", allKeys, time.Now()); got {
		case "due1":
			sawDue = true
		case "new1", "new2":
			sawNew = true
		case "other1", "other2":
			sawSeen = true
		default:
			t.Fatalf("NextKey returned unexpected key %q", got)
		}
	}
	if !sawDue {
		t.Error("due bucket never observed across 1000 draws")
	}
	if !sawNew {
		t.Error("new bucket never observed across 1000 draws")
	}
	if !sawSeen {
		t.Error("seen bucket never observed across 1000 draws (other1/other2 can only come from it)")
	}
}

func TestNextDuePicksFirstRowAcrossKinds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &testutil.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
	}
	s := NewScheduler(repo, drill.CoursePolicy())

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDue ok = false, want true")
	}
	want := DueItem{Kind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす"}
	if got != want {
		t.Errorf("NextDue = %+v, want %+v", got, want)
	}
}

func TestNextDueRequestsABoundedScan(t *testing.T) {
	repo := &testutil.StubProgressRepository{
		DueAcross: []study.Progress{{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ"}},
	}
	s := NewScheduler(repo, drill.CoursePolicy())

	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || !ok {
		t.Fatalf("NextDue = (ok=%v, err=%v), want (true, nil)", ok, err)
	}
	if len(repo.DueAcrossLimits) != 1 || repo.DueAcrossLimits[0] < 2 {
		t.Errorf("DueAcrossKinds called with limits %v, want a single call with limit >= 2", repo.DueAcrossLimits)
	}
}

func TestNextDueSkipsUnresolvableHead(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &testutil.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "ghost-key", DueAt: now},
			{ItemKind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす", DueAt: now.Add(time.Hour)},
		},
	}
	s := NewScheduler(repo, drill.CoursePolicy())
	resolves := func(d DueItem) (bool, error) { return d.ItemKey != "ghost-key", nil }

	got, ok, err := s.NextDueWhere(context.Background(), 1, now, resolves)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDueWhere ok = false, want true (the second row is resolvable)")
	}
	want := DueItem{Kind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす"}
	if got != want {
		t.Errorf("NextDueWhere = %+v, want %+v (the stale head skipped, not a random pick)", got, want)
	}
}

func TestNextDueAllUnresolvableReportsNothingDue(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &testutil.StubProgressRepository{
		DueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "ghost-1", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "kanji_to_reading", ItemKey: "ghost-2", DueAt: now},
		},
	}
	s := NewScheduler(repo, drill.CoursePolicy())

	if _, ok, err := s.NextDueWhere(context.Background(), 1, now, func(DueItem) (bool, error) { return false, nil }); err != nil || ok {
		t.Errorf("NextDueWhere = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDueEmptyListReportsNothingDue(t *testing.T) {
	s := NewScheduler(&testutil.StubProgressRepository{DueAcross: nil}, drill.CoursePolicy())
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDuePropagatesQueueReadFailure(t *testing.T) {
	want := errors.New("queue read failed")
	s := NewScheduler(&testutil.StubProgressRepository{DueAcrossErr: want}, drill.CoursePolicy())
	if _, ok, err := s.NextDue(t.Context(), 1, time.Now()); ok || !errors.Is(err, want) {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, %v)", ok, err, want)
	}
}

func TestNextDueNilSchedulerReportsNothingDue(t *testing.T) {
	var s *Scheduler
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDueNilRepoReportsNothingDue(t *testing.T) {
	s := NewScheduler(nil, drill.CoursePolicy())
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestDueCountsNilSchedulerReturnsNilNoError(t *testing.T) {
	var s *Scheduler
	got, err := s.DueCounts(context.Background(), 1, time.Now(), nil)
	if err != nil || got != nil {
		t.Errorf("DueCounts(nil scheduler) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestDueCountsNilRepoReturnsNilNoError(t *testing.T) {
	s := NewScheduler(nil, drill.CoursePolicy())
	got, err := s.DueCounts(context.Background(), 1, time.Now(), nil)
	if err != nil || got != nil {
		t.Errorf("DueCounts(nil repo) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestForecastNilSchedulerReturnsNilNoError(t *testing.T) {
	var s *Scheduler
	got, err := s.Forecast(context.Background(), 1, time.Now(), 7, nil)
	if err != nil || got != nil {
		t.Errorf("Forecast(nil scheduler) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestForecastNilRepoReturnsNilNoError(t *testing.T) {
	s := NewScheduler(nil, drill.CoursePolicy())
	got, err := s.Forecast(context.Background(), 1, time.Now(), 7, nil)
	if err != nil || got != nil {
		t.Errorf("Forecast(nil repo) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestPickersPlayNothingWithoutADatabase(t *testing.T) {
	pool := []course.Sentence{{Target: "a"}, {Target: "b"}}
	if got, err := drill.SentenceListeningPicker(t.Context(), (*Scheduler)(nil), 1, time.Now())(pool); got != -1 || err != nil {
		t.Errorf("picked %d, %v; want nothing to play", got, err)
	}
}

func TestPoolPickerCountsANewItem(t *testing.T) {
	repo := &testutil.StubProgressRepository{}
	pool := []course.Word{{Text: "harbor"}}
	pick := drill.LessonWordPicker(t.Context(), NewScheduler(repo, drill.CoursePolicy()), 1, time.Now())
	if got, err := pick(pool); got != 0 || err != nil || !slices.Equal(repo.IntroducedCalls, []string{pool[0].ItemKey()}) {
		t.Errorf("pick = %d, %v, introduced = %v, want the one word", got, err, repo.IntroducedCalls)
	}
}
