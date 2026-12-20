package practice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type stubProgressRepository struct {
	due     []study.Progress
	dueErr  error
	seen    map[string]struct{}
	seenErr error

	getResult study.Progress
	getOK     bool
	getErr    error
	upsertErr error
	upserted  []study.Progress // records every Upsert call, in order

	dueAcross       []study.Progress
	dueAcrossErr    error
	dueAcrossLimits []int // records the limit argument of every DueAcrossKinds call

	dueCounts    map[study.ItemKind]int
	dueCountsErr error

	touched      []study.Progress
	touchedErr   error
	touchedSince []time.Time // records the cutoff of every TouchedSince call

	answers    []study.AnswerRecord
	answersErr error

	activityDays []activityDayCall // records every RecordActivityDay call, in order
	activityErr  error

	marks    map[string]string
	marksErr error
	// marksCalls counts every MarksFor call, so tests can pin the fetch-once
	// contract of NextDueWhere/VocabFilter.
	marksCalls int

	introduced map[string]struct{}
	plan       study.DailyPlan
	// noSlots makes IntroduceItem refuse every unmet item, as a spent daily plan does.
	noSlots bool
	// introducedCalls records every key IntroduceItem admitted.
	introducedCalls []string
}

type activityDayCall struct {
	userID int64
	day    time.Time
}

func (s *stubProgressRepository) Get(context.Context, int64, study.ItemKind, string, string) (study.Progress, bool, error) {
	return s.getResult, s.getOK, s.getErr
}

func (s *stubProgressRepository) Upsert(_ context.Context, p study.Progress) error {
	s.upserted = append(s.upserted, p)
	return s.upsertErr
}

func (s *stubProgressRepository) Due(context.Context, int64, study.ItemKind, string, time.Time, int) ([]study.Progress, error) {
	return s.due, s.dueErr
}

func (s *stubProgressRepository) SeenKeys(context.Context, int64, study.ItemKind, string) (map[string]struct{}, error) {
	return s.seen, s.seenErr
}

func (s *stubProgressRepository) Stats(context.Context, int64, study.ItemKind, time.Time) (study.ProgressStats, error) {
	return study.ProgressStats{}, nil
}

func (s *stubProgressRepository) MostMissed(context.Context, int64, study.ItemKind, int) ([]study.Progress, error) {
	return nil, nil
}

func (s *stubProgressRepository) LearnedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return nil, nil
}

func (s *stubProgressRepository) DueCounts(context.Context, int64, time.Time) (map[study.ItemKind]int, error) {
	return s.dueCounts, s.dueCountsErr
}

func (s *stubProgressRepository) TouchedSince(_ context.Context, _ int64, since time.Time) ([]study.Progress, error) {
	s.touchedSince = append(s.touchedSince, since)
	return s.touched, s.touchedErr
}

func (s *stubProgressRepository) AnswersSince(context.Context, int64, time.Time) ([]study.AnswerRecord, error) {
	return s.answers, s.answersErr
}

func (s *stubProgressRepository) DueAcrossKinds(_ context.Context, _ int64, _ time.Time, limit int) ([]study.Progress, error) {
	s.dueAcrossLimits = append(s.dueAcrossLimits, limit)
	return s.dueAcross, s.dueAcrossErr
}

func (s *stubProgressRepository) RecordActivityDay(_ context.Context, userID int64, day time.Time) error {
	s.activityDays = append(s.activityDays, activityDayCall{userID: userID, day: day})
	return s.activityErr
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (s *stubProgressRepository) Streak(context.Context, int64, time.Time) (int, error) {
	return 0, nil
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (s *stubProgressRepository) Forecast(context.Context, int64, time.Time, int) ([]study.ForecastDay, error) {
	return nil, nil
}

// Unused here, but required to satisfy domain.ProgressRepository.
func (s *stubProgressRepository) ResetKind(context.Context, int64, study.ItemKind) error {
	return nil
}

func (s *stubProgressRepository) DeleteGuestProgressBefore(context.Context, time.Time) error {
	return nil
}

func (s *stubProgressRepository) DailyPlan(context.Context, int64, time.Time) (study.DailyPlan, error) {
	return s.plan, nil
}

func (s *stubProgressRepository) SaveDailyPlan(context.Context, int64, study.DailyPlan) error {
	return nil
}

func (s *stubProgressRepository) InitializeDailyPlan(context.Context, int64, string) error {
	return nil
}

func (s *stubProgressRepository) IntroduceItem(_ context.Context, _ int64, _ study.ItemKind, key string, _ time.Time) (bool, error) {
	if s.noSlots {
		return false, nil
	}
	s.introducedCalls = append(s.introducedCalls, key)
	return true, nil
}

func (s *stubProgressRepository) IntroducedKeys(context.Context, int64, study.ItemKind) (map[string]struct{}, error) {
	return s.introduced, nil
}

func (s *stubProgressRepository) Mark(context.Context, int64, string, string) error {
	return errors.New("stubProgressRepository: Mark not implemented")
}

func (s *stubProgressRepository) Unmark(context.Context, int64, string) error {
	return errors.New("stubProgressRepository: Unmark not implemented")
}

func (s *stubProgressRepository) MarksFor(context.Context, int64) (map[string]string, error) {
	s.marksCalls++
	return s.marks, s.marksErr
}

func (s *stubProgressRepository) ApplyMarkWithResets(context.Context, int64, string, string, []study.Progress) error {
	return errors.New("stubProgressRepository: ApplyMarkWithResets not implemented")
}

func (s *stubProgressRepository) RetrievabilityFor(context.Context, int64, study.ItemKind, time.Time) (map[string]float64, error) {
	return nil, nil
}

func (s *stubProgressRepository) ItemProgress(context.Context, int64, study.ItemKind, string) ([]study.Progress, error) {
	return nil, nil
}

var _ study.ProgressRepository = (*stubProgressRepository)(nil)

func TestRecordAnswerNewItemStartsLearning(t *testing.T) {
	repo := &stubProgressRepository{getOK: false}
	s := NewScheduler(repo)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.upserted))
	}
	got := repo.upserted[0]
	if got.UserID != 7 || got.ItemKind != domain.ItemKana || got.ItemKey != "あ" || got.State != fsrs.Learning || got.Correct != 1 {
		t.Errorf("upserted = %+v, want UserID=7 ItemKind=kana ItemKey=あ State=Learning Correct=1", got)
	}
}

func TestRecordAnswerExistingItemAdvances(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		getOK: true,
		getResult: study.Progress{
			UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ",
			State: fsrs.Review, Stability: 5, Difficulty: 5, LastSeen: now.AddDate(0, 0, -5), Correct: 1,
		},
	}
	s := NewScheduler(repo)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", false, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	got := repo.upserted[0]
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
			repo := &stubProgressRepository{getOK: true, getResult: prev}
			s := NewScheduler(repo)
			if err := s.RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", true, study.InputChoice, now.Add(20*time.Second)); err != nil {
				t.Fatal(err)
			}
			if len(repo.upserted) != 0 {
				t.Fatal("early correct answer changed scheduled progress")
			}
			if len(repo.activityDays) != 1 {
				t.Fatal("extra practice did not record activity")
			}
			if err := s.RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", true, study.InputChoice, prev.DueAt); err != nil {
				t.Fatal(err)
			}
			if len(repo.upserted) != 1 {
				t.Fatal("due answer was not recorded")
			}
		})
	}
}

func TestRecordAnswerEarlyMissStillSchedulesRelearning(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{getOK: true, getResult: study.Progress{UserID: 7, ItemKind: domain.ItemKana, ItemKey: "あ", Direction: "forward", State: fsrs.Review, DueAt: now.Add(time.Hour), LastSeen: now.Add(-time.Hour), Stability: 5, Difficulty: 5}}
	if err := NewScheduler(repo).RecordAnswer(t.Context(), 7, domain.ItemKana, "forward", "あ", false, study.InputChoice, now); err != nil {
		t.Fatal(err)
	}
	if len(repo.upserted) != 1 || repo.upserted[0].State != fsrs.Relearning {
		t.Fatal("early miss did not trigger relearning")
	}
}

func TestRecordAnswerGetError(t *testing.T) {
	repo := &stubProgressRepository{getErr: errors.New("boom")}
	s := NewScheduler(repo)
	if err := s.RecordAnswer(context.Background(), 1, domain.ItemKana, "forward", "あ", true, study.InputType, time.Now()); err == nil {
		t.Error("RecordAnswer: want error propagated from repo.Get")
	}
}

func TestRecordAnswerUpsertError(t *testing.T) {
	repo := &stubProgressRepository{upsertErr: errors.New("boom")}
	s := NewScheduler(repo)
	if err := s.RecordAnswer(context.Background(), 1, domain.ItemKana, "forward", "あ", true, study.InputType, time.Now()); err == nil {
		t.Error("RecordAnswer: want error propagated from repo.Upsert")
	}
}

// Listening answers must land on the listening direction's own progress row,
// sharing no bucket with the other three vocab directions.
func TestRecordAnswerVocabListeningUsesOwnDirection(t *testing.T) {
	repo := &stubProgressRepository{getOK: false}
	s := NewScheduler(repo)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "listening", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.upserted))
	}
	got := repo.upserted[0]
	if got.ItemKind != domain.ItemVocab {
		t.Errorf("upserted ItemKind = %q, want vocab", got.ItemKind)
	}
	if got.Direction != "listening" {
		t.Errorf("upserted Direction = %q, want %q (listening's own row, separate from the other three vocab directions)", got.Direction, "listening")
	}
	if got.ItemKey != "水\tみず" {
		t.Errorf("upserted ItemKey = %q, want %q", got.ItemKey, "水\tみず")
	}
}

// A correct listening answer advances the memory state at the persistence layer.
func TestRecordAnswerVocabListeningAdvances(t *testing.T) {
	repo := &stubProgressRepository{getOK: false}
	s := NewScheduler(repo)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "listening", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if got := repo.upserted[0]; got.State != fsrs.Learning || got.Correct != 1 {
		t.Errorf("upserted = %+v, want State=Learning Correct=1 (new item, advanced once)", got)
	}
}

// An answer must mark the learner active on the answer time's local
// calendar day, addressed to the same user whose progress is upserted.
func TestRecordAnswerRecordsActivityDay(t *testing.T) {
	repo := &stubProgressRepository{getOK: false}
	s := NewScheduler(repo)
	now := time.Date(2026, 1, 1, 13, 45, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.activityDays) != 1 {
		t.Fatalf("RecordActivityDay called %d times, want 1", len(repo.activityDays))
	}
	got := repo.activityDays[0]
	if got.userID != 7 {
		t.Errorf("RecordActivityDay userID = %d, want 7", got.userID)
	}
	if !got.day.Equal(now) {
		t.Errorf("RecordActivityDay day = %v, want %v (the answer time, formatted learner-locally by the repo)", got.day, now)
	}
}

// Best-effort: a RecordActivityDay failure must not fail the answer nor
// skip the progress upsert that carries the scoring.
func TestRecordAnswerActivityDayErrorDoesNotFailAnswer(t *testing.T) {
	repo := &stubProgressRepository{getOK: false, activityErr: errors.New("boom")}
	s := NewScheduler(repo)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemKana, "forward", "あ", true, study.InputType, now); err != nil {
		t.Fatalf("RecordAnswer = %v, want nil despite activity-day error (best-effort)", err)
	}
	if len(repo.upserted) != 1 {
		t.Errorf("Upsert called %d times, want 1 (scoring must still happen)", len(repo.upserted))
	}
}

func TestNextKeyEmptyPoolReturnsEmptyWithoutPanic(t *testing.T) {
	s := NewScheduler(&stubProgressRepository{})
	if got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", nil, time.Now()); got != "" {
		t.Errorf("NextKey(empty pool) = %q, want empty string", got)
	}
}

func TestNextKeyNilSchedulerFallsBackToRandom(t *testing.T) {
	var s *Scheduler // deliberately nil (no DB configured)
	keys := []string{"a", "b", "c"}
	got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", keys, time.Now())
	if !slices.Contains(keys, got) {
		t.Errorf("NextKey(nil scheduler) = %q, want one of %v", got, keys)
	}
}

func TestNextKeyNilRepoFallsBackToRandom(t *testing.T) {
	s := NewScheduler(nil)
	keys := []string{"a", "b", "c"}
	got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", keys, time.Now())
	if !slices.Contains(keys, got) {
		t.Errorf("NextKey(nil repo) = %q, want one of %v", got, keys)
	}
}

func TestPickDuePrefersMostOverdueWithinAllowedSet(t *testing.T) {
	repo := &stubProgressRepository{
		due: []study.Progress{
			{ItemKey: "not-in-pool"},
			{ItemKey: "due1"},
			{ItemKey: "due2"},
		},
	}
	s := NewScheduler(repo)
	allowed := map[string]struct{}{"due1": {}, "due2": {}}
	key, ok := s.pickDue(context.Background(), 1, domain.ItemKana, "forward", allowed, nil, time.Now())
	if !ok || key != "due1" {
		t.Errorf("pickDue = (%q, %v), want (due1, true)", key, ok)
	}
}

func TestPickDueNoMatchInAllowedSet(t *testing.T) {
	repo := &stubProgressRepository{due: []study.Progress{{ItemKey: "elsewhere"}}}
	s := NewScheduler(repo)
	_, ok := s.pickDue(context.Background(), 1, domain.ItemKana, "forward", map[string]struct{}{"here": {}}, nil, time.Now())
	if ok {
		t.Error("pickDue: want ok=false when no due item falls within the allowed set")
	}
}

func TestPickDueRepoError(t *testing.T) {
	repo := &stubProgressRepository{dueErr: errors.New("boom")}
	s := NewScheduler(repo)
	_, ok := s.pickDue(context.Background(), 1, domain.ItemKana, "forward", map[string]struct{}{"a": {}}, nil, time.Now())
	if ok {
		t.Error("pickDue: want ok=false on repository error")
	}
}

func TestPickNew(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		repo       *stubProgressRepository
		pool       []string
		seen       map[string]struct{}
		want       string
		wantOK     bool
		wantSlotOn string
	}{
		{"unseen item takes a slot", &stubProgressRepository{}, []string{"a", "b"}, map[string]struct{}{"a": {}}, "b", true, "b"},
		{"kana start at the top of the table", &stubProgressRepository{}, []string{"あ", "い", "う", "ぞ"}, nil, "あ", true, "あ"},
		{"kana met elsewhere also follow table order", &stubProgressRepository{noSlots: true, introduced: map[string]struct{}{"う": {}, "い": {}}}, []string{"あ", "い", "う"}, nil, "い", true, ""},
		{"every item seen", &stubProgressRepository{}, []string{"a", "b"}, map[string]struct{}{"a": {}, "b": {}}, "", false, ""},
		{"no slot left", &stubProgressRepository{noSlots: true}, []string{"a", "b"}, map[string]struct{}{"a": {}}, "", false, ""},
		{"an item met elsewhere goes first and is free", &stubProgressRepository{noSlots: true, introduced: map[string]struct{}{"c": {}}}, []string{"a", "b", "c"}, map[string]struct{}{"a": {}}, "c", true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := NewScheduler(tt.repo)
			key, ok := s.pickNew(context.Background(), 1, domain.ItemKana, "forward", tt.pool, tt.seen, now)
			if key != tt.want || ok != tt.wantOK {
				t.Errorf("pickNew = (%q, %v), want (%q, %v)", key, ok, tt.want, tt.wantOK)
			}
			if tt.wantSlotOn != "" && (len(tt.repo.introducedCalls) != 1 || tt.repo.introducedCalls[0] != tt.wantSlotOn) {
				t.Errorf("IntroduceItem calls = %v, want [%s]", tt.repo.introducedCalls, tt.wantSlotOn)
			}
		})
	}
}

// A learner who already practices hundreds of words must not get a listening
// card for every one of them on the first day: met words start in a rollout
// direction only a few a day, then new words need a daily-plan slot again.
func TestPickNewRollsOutListeningToWordAFewADay(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, taipei)
	direction := string(domain.WordListeningWord)
	started := func(n int, at time.Time, dir string) []study.AnswerRecord {
		out := make([]study.AnswerRecord, n)
		for i := range out {
			out[i] = study.AnswerRecord{ItemKind: domain.ItemVocab, ItemKey: fmt.Sprintf("w%d", i), Direction: dir, AnsweredAt: at, IsNew: true}
		}
		return out
	}
	met := map[string]struct{}{"met": {}}
	tests := []struct {
		name    string
		answers []study.AnswerRecord
		want    string
		wantOK  bool
	}{
		{"a met word starts while today's starts last", started(rolloutDailyStarts-1, now, direction), "met", true},
		{"spent starts leave only a slotted new word", started(rolloutDailyStarts, now, direction), "", false},
		{"other directions do not spend the starts", started(rolloutDailyStarts, now, string(domain.WordKanjiReading)), "met", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &stubProgressRepository{noSlots: true, introduced: met, answers: tt.answers, plan: study.DailyPlan{Timezone: "Asia/Taipei"}}
			key, ok := NewScheduler(repo).pickNew(context.Background(), 1, domain.ItemVocab, direction, []string{"met", "unmet"}, nil, now)
			if key != tt.want || ok != tt.wantOK {
				t.Errorf("pickNew = (%q, %v), want (%q, %v)", key, ok, tt.want, tt.wantOK)
			}
		})
	}

	repo := &stubProgressRepository{noSlots: true, introduced: met, answers: started(rolloutDailyStarts, now, direction), plan: study.DailyPlan{Timezone: "Asia/Taipei"}}
	if key, ok := NewScheduler(repo).pickNew(context.Background(), 1, domain.ItemVocab, string(domain.WordKanjiReading), []string{"met"}, nil, now); key != "met" || !ok {
		t.Errorf("kanji → reading pickNew = (%q, %v), want the met word for free", key, ok)
	}
}

// Over the real table a beginner meets every seion before any dakuon, yoon or
// loanword sound, in the order the kana chart teaches them.
func TestPickNewIntroducesRealKanaInTableOrder(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	pool := NewQuiz(domain.All).PoolKeys(domain.SetAll)
	s := NewScheduler(&stubProgressRepository{})
	seen := make(map[string]struct{}, len(pool))
	got := make([]string, 0, len(pool))
	for range pool {
		key, ok := s.pickNew(context.Background(), 1, domain.ItemKana, "forward", pool, seen, now)
		if !ok {
			t.Fatalf("pickNew stopped after %d kana", len(got))
		}
		got = append(got, key)
		seen[key] = struct{}{}
	}
	var want []string
	for _, k := range domain.All {
		want = append(want, k.ItemKey())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("introduction order = %v, want the kana table order", got[:min(len(got), 10)])
	}
	if got[0] != "あ" || got[len(domain.Gojuon)] != domain.Dakuon[0].ItemKey() || got[len(got)-1] != domain.Gaikoku[len(domain.Gaikoku)-1].ItemKey() {
		t.Errorf("first, first dakuon and last = %s, %s, %s", got[0], got[len(domain.Gojuon)], got[len(got)-1])
	}
}

// A spent daily plan must never let an unseen item through any bucket: the
// learner gets seen items, and nothing at all when none were seen.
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
			repo := &stubProgressRepository{seen: tt.seen, noSlots: true}
			s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(5, 6)))
			for range 200 {
				if got := s.NextKey(context.Background(), 1, domain.ItemCloze, "fill", []string{"a", "b", "c"}, now); !tt.want[got] {
					t.Fatalf("NextKey = %q, want one of %v", got, tt.want)
				}
			}
		})
	}
}

func TestNextKeySeenLookupErrorReturnsEmpty(t *testing.T) {
	repo := &stubProgressRepository{seenErr: errors.New("boom")}
	s := NewScheduler(repo)
	if got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", []string{"a", "b"}, time.Now()); got != "" {
		t.Errorf("NextKey = %q, want empty on repository error", got)
	}
}

// The three key groups are disjoint, so each observed draw proves exactly one
// bucket fired. The fixed seed keeps the 1000 draws deterministic.
func TestNextKeyAllBranchesReachable(t *testing.T) {
	repo := &stubProgressRepository{
		due:  []study.Progress{{ItemKey: "due1"}},
		seen: map[string]struct{}{"due1": {}, "other1": {}, "other2": {}},
	}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(1, 2)))
	allKeys := []string{"due1", "new1", "new2", "other1", "other2"}

	sawDue, sawNew, sawSeen := false, false, false
	for range 1000 {
		switch got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", allKeys, time.Now()); got {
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

// NextDue must trust DueAcrossKinds' ordering and build from due[0], proving
// selection genuinely spans drills instead of one kind.
func TestNextDuePicksFirstRowAcrossKinds(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
	}
	s := NewScheduler(repo)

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

// Skipping unresolvable heads only works when NextDue receives the rows behind
// the head, so the old limit=1 contract would silently break the skip.
func TestNextDueRequestsABoundedScan(t *testing.T) {
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ"}},
	}
	s := NewScheduler(repo)

	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || !ok {
		t.Fatalf("NextDue = (ok=%v, err=%v), want (true, nil)", ok, err)
	}
	if len(repo.dueAcrossLimits) != 1 || repo.dueAcrossLimits[0] < 2 {
		t.Errorf("DueAcrossKinds called with limits %v, want a single call with limit >= 2", repo.dueAcrossLimits)
	}
}

// A stale key left by a data change must be skipped for the next resolvable
// row, never looped on or replaced by a random pick.
func TestNextDueSkipsUnresolvableHead(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "ghost-key", DueAt: now},
			{ItemKind: domain.ItemVerb, Direction: "te", ItemKey: "話す\tはなす", DueAt: now.Add(time.Hour)},
		},
	}
	s := NewScheduler(repo)
	resolves := func(d DueItem) bool { return d.ItemKey != "ghost-key" }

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

// If no scanned row resolves, NextDueWhere reports nothing due instead of
// looping.
func TestNextDueAllUnresolvableReportsNothingDue(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "ghost-1", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "kanji_to_reading", ItemKey: "ghost-2", DueAt: now},
		},
	}
	s := NewScheduler(repo)

	if _, ok, err := s.NextDueWhere(context.Background(), 1, now, func(DueItem) bool { return false }); err != nil || ok {
		t.Errorf("NextDueWhere = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDueEmptyListReportsNothingDue(t *testing.T) {
	s := NewScheduler(&stubProgressRepository{dueAcross: nil})
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDuePropagatesQueueReadFailure(t *testing.T) {
	want := errors.New("queue read failed")
	s := NewScheduler(&stubProgressRepository{dueAcrossErr: want})
	if _, ok, err := s.NextDue(t.Context(), 1, time.Now()); ok || !errors.Is(err, want) {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, %v)", ok, err, want)
	}
}

func TestNextDueNilSchedulerReportsNothingDue(t *testing.T) {
	var s *Scheduler // deliberately nil (no DB configured)
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestNextDueNilRepoReportsNothingDue(t *testing.T) {
	s := NewScheduler(nil)
	if _, ok, err := s.NextDue(context.Background(), 1, time.Now()); err != nil || ok {
		t.Errorf("NextDue = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestDueCountsDelegatesToRepo(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := map[study.ItemKind]int{domain.ItemKana: 3, domain.ItemVocab: 1}
	repo := &stubProgressRepository{dueCounts: want}
	s := NewScheduler(repo)

	got, err := s.DueCounts(context.Background(), 1, now)
	if err != nil {
		t.Fatalf("DueCounts failed: %v", err)
	}
	if got[domain.ItemKana] != 3 || got[domain.ItemVocab] != 1 || got[domain.ItemVerb] != 0 {
		t.Errorf("DueCounts = %+v, want %+v", got, want)
	}
}

func TestDueCountsRepoErrorPropagates(t *testing.T) {
	repo := &stubProgressRepository{dueCountsErr: errors.New("boom")}
	s := NewScheduler(repo)
	if _, err := s.DueCounts(context.Background(), 1, time.Now()); err == nil {
		t.Error("DueCounts: want error propagated from repo.DueCounts")
	}
}

// Nil-safety convention: a missing database degrades to no figures (nil map,
// no error), never an error page or misleading all-zeros.
func TestDueCountsNilSchedulerReturnsNilNoError(t *testing.T) {
	var s *Scheduler // deliberately nil (no DB configured)
	got, err := s.DueCounts(context.Background(), 1, time.Now())
	if err != nil || got != nil {
		t.Errorf("DueCounts(nil scheduler) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestDueCountsNilRepoReturnsNilNoError(t *testing.T) {
	s := NewScheduler(nil)
	got, err := s.DueCounts(context.Background(), 1, time.Now())
	if err != nil || got != nil {
		t.Errorf("DueCounts(nil repo) = (%v, %v), want (nil, nil)", got, err)
	}
}

// Nil-safety convention for the forecast: a missing database degrades to
// no chart data (nil slice, no error), never an error page.
func TestForecastNilSchedulerReturnsNilNoError(t *testing.T) {
	var s *Scheduler // deliberately nil (no DB configured)
	got, err := s.Forecast(context.Background(), 1, time.Now(), 7)
	if err != nil || got != nil {
		t.Errorf("Forecast(nil scheduler) = (%v, %v), want (nil, nil)", got, err)
	}
}

func TestForecastNilRepoReturnsNilNoError(t *testing.T) {
	s := NewScheduler(nil)
	got, err := s.Forecast(context.Background(), 1, time.Now(), 7)
	if err != nil || got != nil {
		t.Errorf("Forecast(nil repo) = (%v, %v), want (nil, nil)", got, err)
	}
}

// A known-marked vocab key must vanish from every NextKey bucket: due, new,
// and random. 500 seeded draws give each bucket many chances to slip up.
func TestNextKeyVocabExcludesKnownMark(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		due:   []study.Progress{{ItemKey: "known-key"}},
		seen:  map[string]struct{}{"known-key": {}},
		marks: map[string]string{"known-key": domain.MarkKnown},
	}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(3, 4)))
	pool := []string{"known-key", "other"}

	for range 500 {
		if got := s.NextKey(context.Background(), 1, domain.ItemVocab, "recognition", pool, now); got == "known-key" {
			t.Fatal("NextKey returned known-marked vocab key from some bucket")
		}
	}
}

// When every vocab key is known-marked there is nothing left to pick.
func TestNextKeyVocabAllKnownReturnsEmpty(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{marks: map[string]string{"a": domain.MarkKnown, "b": domain.MarkKnown}}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(3, 4)))

	if got := s.NextKey(context.Background(), 1, domain.ItemVocab, "recognition", []string{"a", "b"}, now); got != "" {
		t.Errorf("NextKey(all known) = %q, want empty string", got)
	}
}

// Known exclusion is vocab-only: the same mark on a kana key never removes it.
func TestNextKeyKanaNotExcludedByKnownMark(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{marks: map[string]string{"あ": domain.MarkKnown}}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(3, 4)))

	if got := s.NextKey(context.Background(), 1, domain.ItemKana, "forward", []string{"あ"}, now); got != "あ" {
		t.Errorf("NextKey(kana, known-marked key) = %q, want あ (marks only exclude vocab)", got)
	}
}

// Weak items must be picked more often than unmarked due peers:
// SelectionWeight gives the weak key weight 4 against the peer's 1.
func TestPickDueWeakPrioritizedOverDuePeers(t *testing.T) {
	repo := &stubProgressRepository{
		due: []study.Progress{
			{ItemKey: "plain"},
			{ItemKey: "hard"},
		},
	}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(5, 6)))
	allowed := map[string]struct{}{"plain": {}, "hard": {}}
	weak := map[string]struct{}{"hard": {}}

	plain, hard := 0, 0
	for range 1000 {
		key, ok := s.pickDue(context.Background(), 1, domain.ItemVocab, "recognition", allowed, weak, time.Now())
		if !ok {
			t.Fatal("pickDue ok = false, want true")
		}
		switch key {
		case "plain":
			plain++
		case "hard":
			hard++
		}
	}
	if hard <= plain {
		t.Errorf("weak item picked %d times vs plain %d, want weak prioritized", hard, plain)
	}
}

// Without weak marks pickDue stays deterministic: the first allowed row, which is the most overdue.
func TestPickDueNoWeakKeepsEarliestDue(t *testing.T) {
	repo := &stubProgressRepository{
		due: []study.Progress{
			{ItemKey: "first"},
			{ItemKey: "second"},
			{ItemKey: "third"},
		},
	}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(5, 6)))
	allowed := map[string]struct{}{"first": {}, "second": {}, "third": {}}

	key, ok := s.pickDue(context.Background(), 1, domain.ItemVocab, "recognition", allowed, nil, time.Now())
	if !ok || key != "first" {
		t.Errorf("pickDue = (%q, %v), want (first, true)", key, ok)
	}
}

// 今日の復習: a vocab row marked known after the queue was built is skipped,
// the next resolvable row surfaces instead (on the mixed queue).
func TestNextDueExcludesKnownVocabRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "known-key", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
		marks: map[string]string{"known-key": domain.MarkKnown},
	}
	s := NewScheduler(repo)

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDue ok = false, want true")
	}
	want := DueItem{Kind: domain.ItemKana, Direction: "forward", ItemKey: "あ"}
	if got != want {
		t.Errorf("NextDue = %+v, want %+v (known vocab row skipped)", got, want)
	}
}

// Weak marks do not reorder the queue: a weak vocab row was reset to
// due-immediately when marked, so it surfaces at the head like any overdue row.
func TestNextDueWeakVocabKeepsNormalOrdering(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "hard-key", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now.Add(time.Hour)},
		},
		marks: map[string]string{"hard-key": domain.MarkWeak},
	}
	s := NewScheduler(repo)

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("NextDue ok = false, want true")
	}
	want := DueItem{Kind: domain.ItemVocab, Direction: "recognition", ItemKey: "hard-key"}
	if got != want {
		t.Errorf("NextDue = %+v, want %+v (weak row keeps head position)", got, want)
	}
}

// Marks are per-kind semantics, not per-key: a kana row whose key happens to
// carry a mark is never skipped from the mixed queue.
func TestNextDueKnownMarkDoesNotAffectKanaRow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		dueAcross: []study.Progress{
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now},
		},
		marks: map[string]string{"あ": domain.MarkKnown},
	}
	s := NewScheduler(repo)

	got, ok, err := s.NextDue(context.Background(), 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got.ItemKey != "あ" {
		t.Errorf("NextDue = (%+v, %v), want the kana row (marks only exclude vocab)", got, ok)
	}
}

// Marking is independent of progress, so answering an already-marked word
// must still record and advance normally.
func TestRecordAnswerMarkedVocabStillRecords(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{getOK: false, marks: map[string]string{"水\tみず": domain.MarkKnown}}
	s := NewScheduler(repo)

	if err := s.RecordAnswer(context.Background(), 7, domain.ItemVocab, "recognition", "水\tみず", true, study.InputChoice, now); err != nil {
		t.Fatalf("RecordAnswer failed: %v", err)
	}
	if len(repo.upserted) != 1 {
		t.Fatalf("Upsert called %d times, want 1", len(repo.upserted))
	}
	if got := repo.upserted[0]; got.State != fsrs.Learning || got.ItemKey != "水\tみず" {
		t.Errorf("upserted = %+v, want normal advance (State=Learning) despite known mark", got)
	}
}

// A marks lookup failure must degrade to an unfiltered pool, never block practice.
func TestNextKeyVocabMarksErrorDegradesToUnfiltered(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	repo := &stubProgressRepository{
		due:      []study.Progress{{ItemKey: "a"}},
		seen:     map[string]struct{}{"a": {}},
		marksErr: errors.New("boom"),
	}
	s := newSchedulerWithRand(repo, rand.New(rand.NewPCG(3, 4)))
	pool := []string{"a", "b"}

	sawB := false
	for range 500 {
		got := s.NextKey(context.Background(), 1, domain.ItemVocab, "recognition", pool, now)
		if got != "a" && got != "b" {
			t.Fatalf("NextKey returned unexpected key %q", got)
		}
		if got == "b" {
			sawB = true
		}
	}
	if !sawB {
		t.Error("new bucket never reached with marks lookup failing")
	}
}

// NextDueWhere must fetch marks exactly once per call: the old marks==nil
// sentinel re-fetched for every row when MarksFor legitimately returned
// nil,nil or errored.
func TestNextDueWhereFetchesMarksOnce(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for name, repo := range map[string]*stubProgressRepository{
		"nil marks": {dueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "a", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "b", DueAt: now},
			{ItemKind: domain.ItemKana, Direction: "forward", ItemKey: "あ", DueAt: now},
		}},
		"marks error": {dueAcross: []study.Progress{
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "a", DueAt: now},
			{ItemKind: domain.ItemVocab, Direction: "recognition", ItemKey: "b", DueAt: now},
		}, marksErr: errors.New("boom")},
	} {
		t.Run(name, func(t *testing.T) {
			s := NewScheduler(repo)
			if _, ok, err := s.NextDueWhere(context.Background(), 1, now, func(DueItem) bool { return true }); err != nil || !ok {
				t.Fatalf("NextDueWhere = (ok=%v, err=%v), want (true, nil)", ok, err)
			}
			if repo.marksCalls != 1 {
				t.Errorf("MarksFor called %d times, want exactly 1 per NextDueWhere call", repo.marksCalls)
			}
		})
	}
}

// VocabFilter drops known-marked words and keeps everything else, mirroring
// NextKey's marks rule.
func TestVocabFilterDropsKnownKeepsWeakAndUnmarked(t *testing.T) {
	repo := &stubProgressRepository{marks: map[string]string{
		"水\tみず": domain.MarkKnown,
		"火\tひ":  domain.MarkWeak,
	}}
	s := NewScheduler(repo)

	filter := s.VocabFilter(context.Background(), 1)
	if filter == nil {
		t.Fatal("VocabFilter = nil, want a filter")
	}
	got := filter(wordPool)
	if len(got) != len(wordPool)-1 {
		t.Fatalf("filter kept %d of %d words, want %d", len(got), len(wordPool), len(wordPool)-1)
	}
	for _, w := range got {
		if w.ItemKey() == "水\tみず" {
			t.Errorf("filter kept known-marked word %+v", w)
		}
	}
}

// No database configured: no filter, the caller behaves as before.
func TestVocabFilterNilSchedulerAndNilRepoReturnNil(t *testing.T) {
	var s *Scheduler
	if got := s.VocabFilter(context.Background(), 1); got != nil {
		t.Errorf("VocabFilter(nil scheduler) = non-nil, want nil")
	}
	if got := NewScheduler(nil).VocabFilter(context.Background(), 1); got != nil {
		t.Errorf("VocabFilter(nil repo) = non-nil, want nil")
	}
}

// A marks lookup failure degrades to an unfiltered pool, like NextKey.
func TestVocabFilterMarksErrorDegradesToUnfiltered(t *testing.T) {
	repo := &stubProgressRepository{marksErr: errors.New("boom")}
	s := NewScheduler(repo)
	logs := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := s.VocabFilter(context.Background(), 1)(wordPool)
	if len(got) != len(wordPool) {
		t.Errorf("filter kept %d of %d words on marks error, want all", len(got), len(wordPool))
	}
	if !strings.Contains(logs.String(), "failed to load word marks") || !strings.Contains(logs.String(), "boom") {
		t.Errorf("logs = %q, want the marks error", logs.String())
	}
}

// Marks are fetched once per VocabFilter call, not once per word.
func TestVocabFilterFetchesMarksOnce(t *testing.T) {
	repo := &stubProgressRepository{}
	s := NewScheduler(repo)

	s.VocabFilter(context.Background(), 1)(wordPool)
	if repo.marksCalls != 1 {
		t.Errorf("MarksFor called %d times, want exactly 1 per VocabFilter call", repo.marksCalls)
	}
}

// The shadow rating travels in the attempt's Picked field; a correct flag
// alone cannot tell "hard" from "good".
func TestRecordAnswerShadowUsesSelfRating(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	due := map[string]time.Time{}
	for _, rating := range []string{"hard", "good"} {
		repo := &stubProgressRepository{getOK: false}
		attempt := study.AnswerAttempt{Picked: rating}
		if err := NewScheduler(repo).RecordAnswer(t.Context(), 7, domain.ItemShadow, "repeat", "n5:a:0", true, study.InputSpoken, now, attempt); err != nil {
			t.Fatalf("RecordAnswer(%q): %v", rating, err)
		}
		if len(repo.upserted) != 1 {
			t.Fatalf("%q upserts = %d, want 1", rating, len(repo.upserted))
		}
		want, err := study.AdvanceShadow(study.Progress{UserID: 7, ItemKind: domain.ItemShadow, ItemKey: "n5:a:0", Direction: "repeat"}, rating, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := repo.upserted[0]; got != want {
			t.Errorf("%q upserted %+v, want %+v", rating, got, want)
		}
		due[rating] = repo.upserted[0].DueAt
	}
	if !due["hard"].Before(due["good"]) {
		t.Errorf("hard due %v, good due %v, want hard sooner", due["hard"], due["good"])
	}
}

func TestRecordAnswerShadowRejectsMissingRating(t *testing.T) {
	repo := &stubProgressRepository{getOK: false}
	err := NewScheduler(repo).RecordAnswer(t.Context(), 7, domain.ItemShadow, "repeat", "n5:a:0", true, study.InputSpoken, time.Now())
	if err == nil || len(repo.upserted) != 0 {
		t.Errorf("RecordAnswer without a rating = %v with %d upserts, want an error and no write", err, len(repo.upserted))
	}
}
