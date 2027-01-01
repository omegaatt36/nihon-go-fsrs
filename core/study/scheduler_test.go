package study

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
)

const (
	plainKind   ItemKind = "plain"
	orderedKind ItemKind = "ordered"
	markedKind  ItemKind = "marked"
	ratedKind   ItemKind = "rated"
)

var testPolicy = Policy{
	MarkedKinds:        map[ItemKind]bool{markedKind: true},
	WeakWeight:         4,
	OrderedKinds:       map[ItemKind]bool{orderedKind: true},
	RolloutDirections:  map[ItemKind]map[string]bool{plainKind: {"rollout": true}},
	RolloutDailyStarts: 3,
	ExtraDailyStarts:   map[ItemKind]int{plainKind: 2},
	SelfRatedKinds:     map[ItemKind]bool{ratedKind: true},
}

type cardID struct {
	userID    int64
	kind      ItemKind
	direction string
	itemKey   string
}

type stubSchedulerStore struct {
	cards map[cardID]Progress

	due             []Progress
	dueErr          error
	dueAcross       []Progress
	dueAcrossErr    error
	seen            map[string]struct{}
	introduced      map[string]struct{}
	noSlots         bool
	introducedCalls []string
	plan            DailyPlan
	marks           map[string]string
	activeDays      []string
	planErr         error
	seenErr         error
	introducedErr   error
	introduceErr    error
}

var _ SchedulerStore = (*stubSchedulerStore)(nil)

func newStubSchedulerStore() *stubSchedulerStore {
	return &stubSchedulerStore{cards: map[cardID]Progress{}}
}

func (s *stubSchedulerStore) Get(_ context.Context, userID int64, kind ItemKind, direction, itemKey string) (Progress, bool, error) {
	p, ok := s.cards[cardID{userID, kind, direction, itemKey}]
	return p, ok, nil
}

func (s *stubSchedulerStore) Upsert(_ context.Context, p Progress) error {
	s.cards[cardID{p.UserID, p.ItemKind, p.Direction, p.ItemKey}] = p
	return nil
}

func (s *stubSchedulerStore) RecordActivityDay(_ context.Context, _ int64, day time.Time) error {
	s.activeDays = append(s.activeDays, day.Format(time.DateOnly))
	return nil
}

func (s *stubSchedulerStore) Due(context.Context, int64, ItemKind, string, time.Time, int) ([]Progress, error) {
	return s.due, s.dueErr
}

func (s *stubSchedulerStore) SeenKeys(context.Context, int64, ItemKind, string) (map[string]struct{}, error) {
	return s.seen, s.seenErr
}

func (s *stubSchedulerStore) DueAcrossKinds(_ context.Context, _ int64, _ time.Time, limit int) ([]Progress, error) {
	return slices.Clone(s.dueAcross[:min(limit, len(s.dueAcross))]), s.dueAcrossErr
}

func (s *stubSchedulerStore) DailyPlan(context.Context, int64, time.Time) (DailyPlan, error) {
	return s.plan, s.planErr
}

func (s *stubSchedulerStore) SaveDailyPlan(context.Context, int64, DailyPlan) error { return nil }

func (s *stubSchedulerStore) AllowMoreToday(context.Context, int64, int, time.Time) error { return nil }

func (s *stubSchedulerStore) InitializeDailyPlan(context.Context, int64, string) error { return nil }

func (s *stubSchedulerStore) IntroduceItem(_ context.Context, _ int64, _ ItemKind, itemKey string, _ time.Time) (bool, error) {
	if s.noSlots || s.introduceErr != nil {
		return false, s.introduceErr
	}
	s.introducedCalls = append(s.introducedCalls, itemKey)
	return true, nil
}

func (s *stubSchedulerStore) IntroducedKeys(context.Context, int64, ItemKind) (map[string]struct{}, error) {
	return s.introduced, s.introducedErr
}

func (s *stubSchedulerStore) MarksFor(context.Context, int64) (map[string]string, error) {
	return s.marks, nil
}

type historyStore struct {
	*stubSchedulerStore
	answers []AnswerRecord
}

func (s historyStore) AnswersSince(context.Context, int64, time.Time) ([]AnswerRecord, error) {
	return s.answers, nil
}

func seededScheduler(store SchedulerStore) *Scheduler {
	return NewScheduler(store, testPolicy, WithRand(rand.New(rand.NewPCG(5, 6))))
}

func TestNilSchedulerPicksFromThePool(t *testing.T) {
	keys := []string{"a", "b", "c"}
	var nilScheduler *Scheduler
	for name, s := range map[string]*Scheduler{"nil scheduler": nilScheduler, "no store": NewScheduler(nil, testPolicy)} {
		if got, err := s.NextKey(t.Context(), 1, plainKind, "forward", keys, testNow); err != nil || !slices.Contains(keys, got) {
			t.Errorf("%s: NextKey = (%q, %v), want one of %v", name, got, err, keys)
		}
		if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "a", true, InputChoice, testNow, AnswerAttempt{}); err != nil {
			t.Errorf("%s: RecordAnswer = %v, want no error", name, err)
		}
		if _, ok, err := s.NextDue(t.Context(), 1, testNow); ok || err != nil {
			t.Errorf("%s: NextDue = ok %v, err %v, want an empty queue", name, ok, err)
		}
	}
}

func TestPickDue(t *testing.T) {
	allowed := map[string]struct{}{"due1": {}, "due2": {}}
	tests := []struct {
		name  string
		store *stubSchedulerStore
		want  string
	}{
		{"most overdue inside the pool", &stubSchedulerStore{due: []Progress{{ItemKey: "elsewhere"}, {ItemKey: "due1"}, {ItemKey: "due2"}}}, "due1"},
		{"nothing due inside the pool", &stubSchedulerStore{due: []Progress{{ItemKey: "elsewhere"}}}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := seededScheduler(tt.store).pickDue(t.Context(), 1, plainKind, "forward", allowed, nil, testNow)
			if err != nil || key != tt.want {
				t.Errorf("pickDue = (%q, %v), want %q", key, err, tt.want)
			}
		})
	}
}

func TestPickDueFavorsWeakItems(t *testing.T) {
	s := seededScheduler(&stubSchedulerStore{due: []Progress{{ItemKey: "plain"}, {ItemKey: "hard"}}})
	allowed := map[string]struct{}{"plain": {}, "hard": {}}
	weak := map[string]struct{}{"hard": {}}
	picks := map[string]int{}
	for range 1000 {
		key, err := s.pickDue(t.Context(), 1, markedKind, "forward", allowed, weak, testNow)
		if err != nil || key == "" {
			t.Fatalf("pickDue = (%q, %v), want a due item", key, err)
		}
		picks[key]++
	}
	if picks["hard"] < 2*picks["plain"] {
		t.Errorf("weak item picked %d times against %d, want it well ahead", picks["hard"], picks["plain"])
	}
}

func TestNextKeyReportsFailedReads(t *testing.T) {
	boom := errors.New("boom")
	met := map[string]struct{}{"a": {}}
	tests := []struct {
		name      string
		store     *stubSchedulerStore
		direction string
	}{
		{"seen items", &stubSchedulerStore{seenErr: boom}, "forward"},
		{"due items", &stubSchedulerStore{dueErr: boom, noSlots: true}, "forward"},
		{"introduced items", &stubSchedulerStore{introducedErr: boom}, "forward"},
		{"taking a slot", &stubSchedulerStore{introduceErr: boom}, "forward"},
		{"the plan of a gradual rollout", &stubSchedulerStore{introduced: met, planErr: boom, noSlots: true}, "rollout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := seededScheduler(tt.store).NextKey(t.Context(), 1, plainKind, tt.direction, []string{"a", "b"}, testNow)
			if key != "" || !errors.Is(err, boom) {
				t.Errorf("NextKey = (%q, %v), want no key and the store's error", key, err)
			}
		})
	}
}

func TestNextKeyAsksFromTheSourcesItCanRead(t *testing.T) {
	store := &stubSchedulerStore{seen: map[string]struct{}{"a": {}}, dueErr: errors.New("boom"), introducedErr: errors.New("boom")}
	s := seededScheduler(store)
	for range 20 {
		if key, err := s.NextKey(t.Context(), 1, plainKind, "forward", []string{"a", "b"}, testNow); key != "a" || err != nil {
			t.Fatalf("NextKey = (%q, %v), want the seen item a", key, err)
		}
	}
}

func TestNextKeyFromKeepsToItsBuckets(t *testing.T) {
	seen := map[string]struct{}{"due": {}, "later": {}}
	due := []Progress{{ItemKey: "due"}}
	tests := []struct {
		name    string
		store   *stubSchedulerStore
		buckets []Bucket
		pool    []string
		want    string
	}{
		{"new leads when it is named first", &stubSchedulerStore{seen: seen, due: due}, []Bucket{BucketNew, BucketDue}, []string{"later", "due", "new"}, "new"},
		{"due follows once the day has no slot left", &stubSchedulerStore{seen: seen, due: due, noSlots: true}, []Bucket{BucketNew, BucketDue}, []string{"later", "due", "new"}, "due"},
		{"a card that is not due is never repeated", &stubSchedulerStore{seen: seen, noSlots: true}, []Bucket{BucketNew, BucketDue}, []string{"later", "due", "new"}, ""},
		{"seen repeats only when it is named", &stubSchedulerStore{seen: seen, noSlots: true}, []Bucket{BucketNew, BucketSeen}, []string{"later"}, "later"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for range 20 {
				key, err := seededScheduler(tt.store).NextKeyFrom(t.Context(), 1, plainKind, "forward", tt.pool, testNow, tt.buckets...)
				if err != nil || key != tt.want {
					t.Fatalf("NextKeyFrom = (%q, %v), want %q", key, err, tt.want)
				}
			}
		})
	}
}

func TestExtraStartsTakeNoSlot(t *testing.T) {
	started := func(kind ItemKind, direction string, keys ...string) []AnswerRecord {
		var out []AnswerRecord
		for _, key := range keys {
			out = append(out, AnswerRecord{ItemKind: kind, Direction: direction, ItemKey: key, IsNew: true})
		}
		return out
	}
	open := DailyPlan{NewLimit: 5, Introduced: 5, Timezone: "UTC"}
	tests := []struct {
		name    string
		kind    ItemKind
		plan    DailyPlan
		answers []AnswerRecord
		want    string
		left    int
	}{
		{"starts though the limit is spent", plainKind, open, nil, "new", 1},
		{"stops at the policy's number", plainKind, open, started(plainKind, "forward", "a", "b"), "", 0},
		{"other kinds and rollout directions do not count", plainKind, open, append(started(orderedKind, "forward", "a", "b"), started(plainKind, "rollout", "c", "d")...), "new", 1},
		{"a paused plan starts nothing", plainKind, DailyPlan{Timezone: "UTC"}, nil, "", 0},
		{"a kind without extra starts gets none", orderedKind, open, nil, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := historyStore{stubSchedulerStore: &stubSchedulerStore{plan: tt.plan}, answers: tt.answers}
			s := seededScheduler(store)
			key, err := s.NextKeyFrom(t.Context(), 1, tt.kind, "forward", []string{"new"}, testNow, BucketExtra)
			if err != nil || key != tt.want {
				t.Errorf("NextKeyFrom = (%q, %v), want %q", key, err, tt.want)
			}
			if len(store.introducedCalls) != 0 {
				t.Errorf("IntroduceItem calls = %v, want none", store.introducedCalls)
			}
			if left, err := s.PlannedLeft(t.Context(), 1, tt.kind, "forward", []string{"new"}, testNow); err != nil || left != tt.left {
				t.Errorf("PlannedLeft = (%d, %v), want %d", left, err, tt.left)
			}
		})
	}
}

func TestPlannedLeftCountsEachItemOnce(t *testing.T) {
	store := &stubSchedulerStore{
		plan:       DailyPlan{NewLimit: 5, Timezone: "UTC"},
		seen:       map[string]struct{}{"due": {}, "later": {}},
		introduced: map[string]struct{}{"due": {}, "later": {}, "met": {}},
		due:        []Progress{{ItemKey: "due"}, {ItemKey: "another lesson"}},
	}
	left, err := seededScheduler(store).PlannedLeft(t.Context(), 1, plainKind, "forward", []string{"due", "later", "met", "a", "b", "c"}, testNow)
	if want := 4; err != nil || left != want {
		t.Errorf("PlannedLeft = (%d, %v), want %d: one due, one met and two extra starts", left, err, want)
	}
}

func TestNextDueWhereReportsAFailedCheck(t *testing.T) {
	boom := errors.New("boom")
	s := seededScheduler(&stubSchedulerStore{dueAcross: []Progress{{ItemKind: plainKind, Direction: "forward", ItemKey: "a"}}})
	_, ok, err := s.NextDueWhere(t.Context(), 1, testNow, func(DueItem) (bool, error) { return false, boom })
	if ok || !errors.Is(err, boom) {
		t.Errorf("NextDueWhere = ok %v, err %v, want the check's error", ok, err)
	}
}

func TestPickNew(t *testing.T) {
	tests := []struct {
		name       string
		store      *stubSchedulerStore
		kind       ItemKind
		pool       []string
		seen       map[string]struct{}
		want       string
		wantSlotOn string
	}{
		{"an unseen item takes a slot", &stubSchedulerStore{}, plainKind, []string{"a", "b"}, map[string]struct{}{"a": {}}, "b", "b"},
		{"an ordered kind starts at the top", &stubSchedulerStore{}, orderedKind, []string{"1", "2", "3"}, nil, "1", "1"},
		{"met items of an ordered kind keep the order", &stubSchedulerStore{noSlots: true, introduced: map[string]struct{}{"3": {}, "2": {}}}, orderedKind, []string{"1", "2", "3"}, nil, "2", ""},
		{"every item seen", &stubSchedulerStore{}, plainKind, []string{"a", "b"}, map[string]struct{}{"a": {}, "b": {}}, "", ""},
		{"no slot left", &stubSchedulerStore{noSlots: true}, plainKind, []string{"a", "b"}, map[string]struct{}{"a": {}}, "", ""},
		{"a met item goes first and is free", &stubSchedulerStore{noSlots: true, introduced: map[string]struct{}{"c": {}}}, plainKind, []string{"a", "b", "c"}, map[string]struct{}{"a": {}}, "c", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, err := seededScheduler(tt.store).pickNew(t.Context(), 1, tt.kind, "forward", tt.pool, tt.seen, nil, testNow)
			if err != nil || key != tt.want {
				t.Errorf("pickNew = (%q, %v), want %q", key, err, tt.want)
			}
			if tt.wantSlotOn != "" && !slices.Equal(tt.store.introducedCalls, []string{tt.wantSlotOn}) {
				t.Errorf("IntroduceItem calls = %v, want [%s]", tt.store.introducedCalls, tt.wantSlotOn)
			}
		})
	}
}

func TestPickNewRollsOutADirectionAFewADay(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 2, 9, 0, 0, 0, taipei)
	started := func(n int, direction string) []AnswerRecord {
		out := make([]AnswerRecord, n)
		for i := range out {
			out[i] = AnswerRecord{ItemKind: plainKind, ItemKey: fmt.Sprintf("w%d", i), Direction: direction, AnsweredAt: now, IsNew: true}
		}
		return out
	}
	tests := []struct {
		name      string
		answers   []AnswerRecord
		direction string
		want      string
	}{
		{"a met item starts while today's starts last", started(testPolicy.RolloutDailyStarts-1, "rollout"), "rollout", "met"},
		{"spent starts leave only a slotted new item", started(testPolicy.RolloutDailyStarts, "rollout"), "rollout", ""},
		{"other directions do not spend the starts", started(testPolicy.RolloutDailyStarts, "other"), "rollout", "met"},
		{"a direction without a rollout is never limited", started(testPolicy.RolloutDailyStarts, "forward"), "forward", "met"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := historyStore{
				stubSchedulerStore: &stubSchedulerStore{noSlots: true, introduced: map[string]struct{}{"met": {}}, plan: DailyPlan{Timezone: "Asia/Taipei"}},
				answers:            tt.answers,
			}
			key, err := seededScheduler(store).pickNew(t.Context(), 1, plainKind, tt.direction, []string{"met", "unmet"}, nil, nil, now)
			if err != nil || key != tt.want {
				t.Errorf("pickNew = (%q, %v), want %q", key, err, tt.want)
			}
		})
	}
}

func TestKnownMarksApplyOnlyToMarkedKinds(t *testing.T) {
	store := &stubSchedulerStore{marks: map[string]string{"k": "known"}}
	s := seededScheduler(store)
	if got, err := s.NextKey(t.Context(), 1, markedKind, "forward", []string{"k"}, testNow); got != "" || err != nil {
		t.Errorf("NextKey(marked kind, known item) = (%q, %v), want nothing", got, err)
	}
	store.seen = map[string]struct{}{"k": {}}
	if got, err := s.NextKey(t.Context(), 1, plainKind, "forward", []string{"k"}, testNow); got != "k" || err != nil {
		t.Errorf("NextKey(plain kind, known item) = (%q, %v), want k", got, err)
	}

	store.dueAcross = []Progress{
		{ItemKind: markedKind, Direction: "forward", ItemKey: "k"},
		{ItemKind: plainKind, Direction: "forward", ItemKey: "k"},
	}
	item, ok, err := s.NextDue(t.Context(), 1, testNow)
	if err != nil || !ok || item.Kind != plainKind {
		t.Errorf("NextDue = %+v, ok %v, err %v, want the plain row", item, ok, err)
	}
}

func TestNextMarkLeadsNewItems(t *testing.T) {
	pool := []string{"a", "b", "asked", "c"}
	marks := map[string]string{"asked": "next"}
	set := func(keys ...string) map[string]struct{} {
		out := map[string]struct{}{}
		for _, k := range keys {
			out[k] = struct{}{}
		}
		return out
	}
	tests := []struct {
		name  string
		store *stubSchedulerStore
		want  string
	}{
		{"before the other unseen items", &stubSchedulerStore{marks: marks}, "asked"},
		{"before items met in another direction", &stubSchedulerStore{marks: marks, introduced: set("a", "b")}, "asked"},
		{"still first once reserved, with no slot left", &stubSchedulerStore{marks: marks, introduced: set("a", "asked", "b"), noSlots: true}, "asked"},
		{"waits for a slot like any new item", &stubSchedulerStore{marks: marks, noSlots: true}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := seededScheduler(tt.store)
			got, err := s.NextKey(t.Context(), 1, markedKind, "forward", pool, testNow)
			if err != nil || got != tt.want {
				t.Errorf("NextKey = (%q, %v), want %q", got, err, tt.want)
			}
		})
	}

	store := &stubSchedulerStore{introduced: set("asked")}
	if got, err := seededScheduler(store).pickNew(t.Context(), 1, markedKind, "forward", pool, set("asked"), set("asked"), testNow); err != nil || got == "asked" || got == "" {
		t.Errorf("pickNew after the answer = (%q, %v), want another new item", got, err)
	}
}

func TestAnswerWithRequestIDRequiresAtomicRecording(t *testing.T) {
	store := newStubSchedulerStore()
	err := seededScheduler(store).RecordAnswer(t.Context(), 1, plainKind, "forward", "sample", false, InputChoice, testNow, AnswerAttempt{ID: "retry"})
	if !errors.Is(err, errors.ErrUnsupported) || len(store.cards) != 0 {
		t.Fatalf("unsupported request changed progress or returned the wrong error: cards=%v err=%v", store.cards, err)
	}
}

func TestRecordAnswerDirectionsAccumulateIndependently(t *testing.T) {
	store := newStubSchedulerStore()
	s := seededScheduler(store)
	ctx := t.Context()
	now := testNow
	for i := range 3 {
		if err := s.RecordAnswer(ctx, 1, plainKind, "forward", "item", true, InputType, now, AnswerAttempt{}); err != nil {
			t.Fatalf("answer #%d: %v", i, err)
		}
		now = store.cards[cardID{1, plainKind, "forward", "item"}].DueAt
	}
	if err := s.RecordAnswer(ctx, 1, plainKind, "backward", "item", false, InputType, now, AnswerAttempt{}); err != nil {
		t.Fatal(err)
	}

	forward := store.cards[cardID{1, plainKind, "forward", "item"}]
	if forward.State != fsrs.Review || forward.Correct != 3 || forward.Wrong != 0 {
		t.Errorf("forward = %v %d/%d, want Review 3/0", forward.State, forward.Correct, forward.Wrong)
	}
	backward := store.cards[cardID{1, plainKind, "backward", "item"}]
	if backward.State != fsrs.Learning || backward.Correct != 0 || backward.Wrong != 1 {
		t.Errorf("backward = %v %d/%d, want Learning 0/1", backward.State, backward.Correct, backward.Wrong)
	}
	if len(store.activeDays) != 4 {
		t.Errorf("activity days recorded %d times, want once per answer", len(store.activeDays))
	}
}

func TestRecordAnswerMarksTheLearnersDay(t *testing.T) {
	taipei, err := time.LoadLocation("Asia/Taipei")
	if err != nil {
		t.Fatal(err)
	}
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	morning := time.Date(2026, 12, 22, 8, 0, 0, 0, newYork).In(taipei)
	evening := time.Date(2026, 12, 22, 20, 0, 0, 0, newYork).In(taipei)
	tests := []struct {
		name string
		plan DailyPlan
		err  error
		want []string
	}{
		{"in the plan's zone", DailyPlan{Timezone: "America/New_York"}, nil, []string{"2026-12-22", "2026-12-22"}},
		{"as given when the plan cannot be read", DailyPlan{}, errors.New("boom"), []string{"2026-12-22", "2026-12-23"}},
		{"as given without a zone", DailyPlan{}, nil, []string{"2026-12-22", "2026-12-23"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newStubSchedulerStore()
			store.plan, store.planErr = tt.plan, tt.err
			for _, at := range []time.Time{morning, evening} {
				if err := seededScheduler(store).RecordAnswer(t.Context(), 1, plainKind, "forward", "item", true, InputChoice, at, AnswerAttempt{}); err != nil {
					t.Fatal(err)
				}
			}
			if !slices.Equal(store.activeDays, tt.want) {
				t.Errorf("active days = %v, want %v", store.activeDays, tt.want)
			}
		})
	}
}

func TestRecordAnswerEarlyPracticeKeepsTheSchedule(t *testing.T) {
	store := newStubSchedulerStore()
	s := seededScheduler(store)
	if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "item", true, InputChoice, testNow, AnswerAttempt{}); err != nil {
		t.Fatal(err)
	}
	first := store.cards[cardID{1, plainKind, "forward", "item"}]
	if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "item", true, InputChoice, testNow.Add(time.Second), AnswerAttempt{}); err != nil {
		t.Fatal(err)
	}
	if got := store.cards[cardID{1, plainKind, "forward", "item"}]; got != first {
		t.Errorf("early practice changed the card: %+v, want %+v", got, first)
	}
}

func TestRecordAnswerSelfRatedKindUsesTheRating(t *testing.T) {
	store := newStubSchedulerStore()
	s := seededScheduler(store)
	if err := s.RecordAnswer(t.Context(), 1, ratedKind, "repeat", "line", true, InputChoice, testNow, AnswerAttempt{Picked: "again"}); err != nil {
		t.Fatal(err)
	}
	if got := store.cards[cardID{1, ratedKind, "repeat", "line"}]; got.Wrong != 1 {
		t.Errorf("self-rated again = %d/%d, want a miss", got.Correct, got.Wrong)
	}
}

func TestRecordAnswerToAnUntaughtItem(t *testing.T) {
	tests := []struct {
		name     string
		untaught bool
		correct  bool
		met      bool
		learned  bool
	}{
		{"a right first answer skips the learning steps", true, true, false, true},
		{"a wrong one starts them", true, false, false, false},
		{"a taught item starts them either way", false, true, false, false},
		{"a card that exists keeps its steps", true, true, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := newStubSchedulerStore()
			s, at := seededScheduler(store), testNow
			if tt.met {
				if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "item", false, InputChoice, at, AnswerAttempt{}); err != nil {
					t.Fatal(err)
				}
				at = at.Add(2 * time.Minute)
			}
			if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "item", tt.correct, InputChoice, at, AnswerAttempt{Untaught: tt.untaught}); err != nil {
				t.Fatal(err)
			}
			card := store.cards[cardID{1, plainKind, "forward", "item"}]
			if gap := card.DueAt.Sub(at); card.InReview() != tt.learned || (gap > 48*time.Hour) != tt.learned {
				t.Errorf("card in review = %v, due after %v; want learned %v", card.InReview(), gap, tt.learned)
			}
		})
	}
}

type restingStore struct {
	*stubSchedulerStore
	misses []time.Time
	err    error
}

func (s *restingStore) MissesSince(_ context.Context, _ int64, _ ItemKind, _, _ string, since time.Time) ([]time.Time, error) {
	var out []time.Time
	for _, at := range s.misses {
		if at.After(since) {
			out = append(out, at)
		}
	}
	return out, s.err
}

func (s *restingStore) RestingCards(context.Context, int64, time.Time) ([]Progress, error) {
	return nil, nil
}

func (s *restingStore) EndRest(context.Context, int64, ItemKind, string, string, time.Time) (bool, error) {
	return false, nil
}

func TestACardMissedOnManyDaysRests(t *testing.T) {
	const day = 24 * time.Hour
	rule := RestRule{MissedDays: 3, Window: 10 * day, For: 14 * day, Never: map[ItemKind]bool{ratedKind: true}}
	daysAgo := func(days ...int) []time.Time {
		var out []time.Time
		for _, d := range days {
			out = append(out, testNow.Add(-time.Duration(d)*day))
		}
		return out
	}
	rested := testNow.Add(14 * day)
	tests := []struct {
		name        string
		kind        ItemKind
		misses      []time.Time
		readErr     error
		restedUntil time.Time
		want        time.Time
	}{
		{name: "missed on the third day", kind: plainKind, misses: daysAgo(2, 1), want: rested},
		{name: "several misses in one day are one day", kind: plainKind, misses: daysAgo(1, 1, 1)},
		{name: "misses before the window", kind: plainKind, misses: daysAgo(20, 1)},
		{name: "misses before the last rest", kind: plainKind, misses: daysAgo(6, 5, 1), restedUntil: testNow.Add(-2 * day)},
		{name: "practice during a rest keeps its end", kind: plainKind, restedUntil: testNow.Add(3 * day), want: testNow.Add(3 * day)},
		{name: "a kind that never rests", kind: ratedKind, misses: daysAgo(3, 2, 1)},
		{name: "unreadable misses", kind: plainKind, misses: daysAgo(3, 2, 1), readErr: errors.New("boom")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &restingStore{stubSchedulerStore: newStubSchedulerStore(), misses: tt.misses, err: tt.readErr}
			id := cardID{1, tt.kind, "forward", "item"}
			store.cards[id] = Progress{UserID: 1, ItemKind: tt.kind, Direction: "forward", ItemKey: "item", RestedUntil: tt.restedUntil}
			s := NewScheduler(store, Policy{Rest: rule})
			if err := s.RecordAnswer(t.Context(), 1, tt.kind, "forward", "item", false, InputChoice, testNow, AnswerAttempt{}); err != nil {
				t.Fatal(err)
			}
			got := store.cards[id]
			if got.Wrong != 1 {
				t.Errorf("wrong = %d, want the miss recorded", got.Wrong)
			}
			if tt.want.IsZero() {
				if got.RestedUntil.After(testNow) || got.DueAt.After(testNow.Add(day)) {
					t.Errorf("card rests until %v, due %v; want it back soon", got.RestedUntil, got.DueAt)
				}
				return
			}
			if !got.RestedUntil.Equal(tt.want) || !got.DueAt.Equal(tt.want) {
				t.Errorf("card rests until %v, due %v; want both %v", got.RestedUntil, got.DueAt, tt.want)
			}
		})
	}
}

func TestARightAnswerDuringARestKeepsItsEnd(t *testing.T) {
	store := &restingStore{stubSchedulerStore: newStubSchedulerStore()}
	id := cardID{1, plainKind, "forward", "item"}
	until := testNow.Add(3 * 24 * time.Hour)
	store.cards[id] = Progress{UserID: 1, ItemKind: plainKind, Direction: "forward", ItemKey: "item", RestedUntil: until, DueAt: until}
	s := NewScheduler(store, Policy{Rest: RestRule{MissedDays: 3, Window: 10 * 24 * time.Hour, For: 14 * 24 * time.Hour}})
	if err := s.RecordAnswer(t.Context(), 1, plainKind, "forward", "item", true, InputChoice, testNow, AnswerAttempt{}); err != nil {
		t.Fatal(err)
	}
	if got := store.cards[id]; !got.RestedUntil.Equal(until) || !got.DueAt.Equal(until) {
		t.Errorf("card rests until %v, due %v; want both still %v", got.RestedUntil, got.DueAt, until)
	}
}

func TestParseTimezoneRefusesTheServerZone(t *testing.T) {
	for _, name := range []string{"", "Local", "Nowhere/City"} {
		if _, err := ParseTimezone(name); err == nil {
			t.Errorf("ParseTimezone(%q) = nil error, want an error", name)
		}
	}
	if loc, err := ParseTimezone("Asia/Taipei"); err != nil || loc.String() != "Asia/Taipei" {
		t.Errorf("ParseTimezone(Asia/Taipei) = %v, %v", loc, err)
	}
}

func TestDueFiguresLeaveOutWhatCannotBeAsked(t *testing.T) {
	zone := time.FixedZone("UTC+8", 8*60*60)
	now := time.Date(2026, 3, 1, 9, 0, 0, 0, zone)
	card := func(kind ItemKind, key string, due time.Time) Progress {
		return Progress{ItemKind: kind, Direction: "forward", ItemKey: key, DueAt: due}
	}
	s := seededScheduler(&stubSchedulerStore{
		marks: map[string]string{"mastered": "known", "shaky": "weak"},
		dueAcross: []Progress{
			card(markedKind, "mastered", now.AddDate(0, 0, -3)),
			card(plainKind, "deleted", now.AddDate(0, 0, -2)),
			card(markedKind, "shaky", now.AddDate(0, 0, -1)),
			card(plainKind, "mastered", now),
		},
	})
	asks := func(d DueItem) (bool, error) { return d.ItemKey != "deleted", nil }

	counts, err := s.DueCounts(t.Context(), 1, now, asks)
	if want := map[ItemKind]int{markedKind: 1, plainKind: 1}; err != nil || !maps.Equal(counts, want) {
		t.Errorf("DueCounts = %v, %v; want %v", counts, err, want)
	}
	forecast, err := s.Forecast(t.Context(), 1, now, 2, asks)
	if want := []ForecastDay{{Date: "2026-03-01", DueCount: 2}, {Date: "2026-03-02"}}; err != nil || !slices.Equal(forecast, want) {
		t.Errorf("Forecast = %v, %v; want %v", forecast, err, want)
	}
}

func TestDueFiguresReportFailedReads(t *testing.T) {
	boom := errors.New("boom")
	card := []Progress{{ItemKind: plainKind, Direction: "forward", ItemKey: "a"}}
	asks := func(DueItem) (bool, error) { return true, nil }
	tests := []struct {
		name  string
		store *stubSchedulerStore
		asks  func(DueItem) (bool, error)
	}{
		{"the queue", &stubSchedulerStore{dueAcrossErr: boom}, asks},
		{"what can be asked", &stubSchedulerStore{dueAcross: card}, func(DueItem) (bool, error) { return false, boom }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := seededScheduler(tt.store)
			if _, err := s.DueCounts(t.Context(), 1, testNow, tt.asks); !errors.Is(err, boom) {
				t.Errorf("DueCounts error = %v, want boom", err)
			}
			if _, err := s.Forecast(t.Context(), 1, testNow, 7, tt.asks); !errors.Is(err, boom) {
				t.Errorf("Forecast error = %v, want boom", err)
			}
		})
	}
}
