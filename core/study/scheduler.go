package study

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

const (
	dueWeight = 0.60
	newWeight = 0.25
)

const DueScanLimit = 2000

const dueAcrossKindsLimit = 10

const maxAnswerAttempts = 5

const (
	// MarkKnown takes an item out of practice and counts it as learned.
	MarkKnown = "known"
	// MarkWeak makes an item come up more often.
	MarkWeak = "weak"
	// MarkNext puts an item first among the new ones.
	MarkNext = "next"
)

// Policy is what an app adds to the shared scheduler. The zero value treats every kind
// alike: no marks, new items in random order and no limit on starting a new direction.
type Policy struct {
	// MarkedKinds are the kinds whose items the learner can mark. The scheduler ignores
	// a mark on any other kind.
	MarkedKinds map[ItemKind]bool
	// WeakWeight is how many times likelier an item marked weak comes up.
	WeakWeight float64
	// OrderedKinds introduce new items in the pool's order instead of at random.
	OrderedKinds map[ItemKind]bool
	// RolloutDirections are directions added to items the learner may already know by
	// the hundred. Only RolloutDailyStarts of them start a day, or the first day would
	// flood the reviews after it.
	RolloutDirections  map[ItemKind]map[string]bool
	RolloutDailyStarts int
	// ExtraDailyStarts is how many new items of a kind BucketExtra starts in a day. They
	// take no slot of the learner's daily limit.
	ExtraDailyStarts map[ItemKind]int
	// SelfRatedKinds take AnswerAttempt.Picked as an "again", "hard" or "good" rating
	// instead of right or wrong.
	SelfRatedKinds map[ItemKind]bool
	Rest           RestRule
}

// RestRule takes a card missed on MissedDays different days within Window out of the
// queue for For. A zero MissedDays never rests a card, and kinds in Never always stay
// in the queue.
type RestRule struct {
	MissedDays int
	Window     time.Duration
	For        time.Duration
	Never      map[ItemKind]bool
}

// SchedulerStore is what every Scheduler needs. A store can offer more by also
// implementing AnswerRecorder, AnswerHistory, MarkReader or RestStore.
type SchedulerStore interface {
	CardStore
	QueueReader
	NewItemStore
}

// Scheduler picks the next item and records answers. A nil Scheduler, or one without a
// store, picks at random and records nothing. It is safe for concurrent use.
type Scheduler struct {
	store  SchedulerStore
	policy Policy
	// why: *rand.Rand is not safe for concurrent use
	rngMu sync.Mutex
	rng   *rand.Rand
}

type SchedulerOption func(*Scheduler)

func WithRand(rng *rand.Rand) SchedulerOption {
	return func(s *Scheduler) { s.rng = rng }
}

func NewScheduler(store SchedulerStore, policy Policy, opts ...SchedulerOption) *Scheduler {
	s := &Scheduler{store: store, policy: policy}
	for _, opt := range opts {
		opt(s)
	}
	if s.rng == nil {
		s.rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	return s
}

func (s *Scheduler) ready() bool {
	return s != nil && s.store != nil
}

func (s *Scheduler) marks(ctx context.Context, userID int64) map[string]string {
	reader, ok := s.store.(MarkReader)
	if !ok {
		return nil
	}
	marks, err := reader.MarksFor(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load item marks; picking without them", "error", err)
		return nil
	}
	return marks
}

// Bucket is a source of questions.
type Bucket int

const (
	// BucketDue holds the cards to review now.
	BucketDue Bucket = iota
	// BucketNew holds items not asked in this direction, within the daily limit.
	BucketNew
	// BucketExtra is BucketNew under Policy.ExtraDailyStarts instead of the daily limit.
	BucketExtra
	// BucketSeen holds every item asked before in this direction, due or not.
	BucketSeen
)

// NextKey picks from allKeys, and returns "" when nothing is due or seen and today has
// no room for a new item. An error means progress could not be read, so "" then does
// not say the pool is spent.
func (s *Scheduler) NextKey(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, now time.Time) (string, error) {
	return s.nextKey(ctx, userID, kind, direction, allKeys, now, s.rollBuckets)
}

// NextKeyFrom tries only the given buckets, in that order. Leave out BucketSeen and it
// returns "" rather than repeat a card that is not due.
func (s *Scheduler) NextKeyFrom(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, now time.Time, buckets ...Bucket) (string, error) {
	return s.nextKey(ctx, userID, kind, direction, allKeys, now, func() []Bucket { return buckets })
}

func (s *Scheduler) rollBuckets() []Bucket {
	switch roll := s.randFloat64(); {
	case roll < dueWeight:
		return []Bucket{BucketDue, BucketNew, BucketSeen}
	case roll < dueWeight+newWeight:
		return []Bucket{BucketNew, BucketSeen, BucketDue}
	default:
		return []Bucket{BucketSeen, BucketDue, BucketNew}
	}
}

func (s *Scheduler) nextKey(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, now time.Time, buckets func() []Bucket) (string, error) {
	if len(allKeys) == 0 {
		return "", nil
	}
	if !s.ready() {
		return allKeys[rand.IntN(len(allKeys))], nil
	}

	var weak, next map[string]struct{}
	if s.policy.MarkedKinds[kind] {
		marks := s.marks(ctx, userID)
		kept := make([]string, 0, len(allKeys))
		for _, k := range allKeys {
			switch marks[k] {
			case "":
			case MarkKnown:
				continue
			case MarkWeak:
				if weak == nil {
					weak = make(map[string]struct{})
				}
				weak[k] = struct{}{}
			case MarkNext:
				if next == nil {
					next = make(map[string]struct{})
				}
				next[k] = struct{}{}
			}
			kept = append(kept, k)
		}
		if len(kept) == 0 {
			return "", nil
		}
		allKeys = kept
	}

	allowed := make(map[string]struct{}, len(allKeys))
	for _, k := range allKeys {
		allowed[k] = struct{}{}
	}
	seen, err := s.store.SeenKeys(ctx, userID, kind, direction)
	if err != nil {
		return "", fmt.Errorf("load seen items: %w", err)
	}

	pick := func(bucket Bucket) (string, error) {
		switch bucket {
		case BucketDue:
			return s.pickDue(ctx, userID, kind, direction, allowed, weak, now)
		case BucketNew:
			return s.pickNew(ctx, userID, kind, direction, allKeys, seen, next, now)
		case BucketExtra:
			return s.pickUnseen(ctx, userID, kind, direction, allKeys, seen, next, now, s.startExtra)
		case BucketSeen:
			return s.pickSeen(allKeys, seen), nil
		default:
			return "", fmt.Errorf("unknown bucket %d", bucket)
		}
	}
	var failed error
	for _, bucket := range buckets() {
		key, err := pick(bucket)
		if err != nil {
			failed = errors.Join(failed, err)
			continue
		}
		if key != "" {
			if failed != nil {
				slog.WarnContext(ctx, "picked an item without reading every source", "kind", kind, "error", failed)
			}
			return key, nil
		}
	}
	return "", failed
}

// PlannedLeft counts the items that BucketExtra and BucketDue can still ask today, each
// once.
func (s *Scheduler) PlannedLeft(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, now time.Time) (int, error) {
	if !s.ready() || len(allKeys) == 0 {
		return 0, nil
	}
	seen, err := s.store.SeenKeys(ctx, userID, kind, direction)
	if err != nil {
		return 0, fmt.Errorf("load seen items: %w", err)
	}
	met, unmet, err := s.unseen(ctx, userID, kind, allKeys, seen)
	if err != nil {
		return 0, err
	}
	room, err := s.extraLeft(ctx, userID, kind, now)
	if err != nil {
		return 0, err
	}
	due, err := s.store.Due(ctx, userID, kind, direction, now, DueScanLimit)
	if err != nil {
		return 0, fmt.Errorf("load due items: %w", err)
	}
	left := len(met) + min(room, len(unmet))
	for _, p := range due {
		if slices.Contains(allKeys, p.ItemKey) {
			left++
		}
	}
	return left, nil
}

func (s *Scheduler) pickDue(ctx context.Context, userID int64, kind ItemKind, direction string, allowed, weak map[string]struct{}, now time.Time) (string, error) {
	due, err := s.store.Due(ctx, userID, kind, direction, now, DueScanLimit)
	if err != nil {
		return "", fmt.Errorf("load due items: %w", err)
	}
	var candidates []string
	anyWeak := false
	for _, p := range due {
		if _, ok := allowed[p.ItemKey]; !ok {
			continue
		}
		candidates = append(candidates, p.ItemKey)
		if _, ok := weak[p.ItemKey]; ok {
			anyWeak = true
		}
	}
	if len(candidates) == 0 {
		return "", nil
	}
	if !anyWeak || len(candidates) == 1 {
		return candidates[0], nil
	}
	weight := func(key string) float64 {
		if _, ok := weak[key]; ok {
			return max(s.policy.WeakWeight, 1)
		}
		return 1
	}
	total := 0.0
	for _, k := range candidates {
		total += weight(k)
	}
	r := s.randFloat64() * total
	for _, k := range candidates {
		r -= weight(k)
		if r < 0 {
			return k, nil
		}
	}
	return candidates[len(candidates)-1], nil
}

type startFunc func(ctx context.Context, userID int64, kind ItemKind, keys []string, now time.Time) (string, error)

func (s *Scheduler) pickNew(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, seen, next map[string]struct{}, now time.Time) (string, error) {
	return s.pickUnseen(ctx, userID, kind, direction, allKeys, seen, next, now, s.introduceOne)
}

func (s *Scheduler) pickUnseen(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, seen, next map[string]struct{}, now time.Time, start startFunc) (string, error) {
	met, unmet, err := s.unseen(ctx, userID, kind, allKeys, seen)
	if err != nil {
		return "", err
	}
	if asked := keysIn(unmet, next); len(asked) > 0 {
		key, err := start(ctx, userID, kind, asked, now)
		if err != nil || key != "" {
			return key, err
		}
	}
	if len(met) > 0 {
		left, err := s.rolloutLeft(ctx, userID, kind, direction, now)
		if err != nil {
			return "", err
		}
		if left {
			if reserved := keysIn(met, next); len(reserved) > 0 {
				met = reserved
			}
			return s.pickIntro(kind, met), nil
		}
	}
	if len(unmet) == 0 {
		return "", nil
	}
	return start(ctx, userID, kind, unmet, now)
}

func (s *Scheduler) unseen(ctx context.Context, userID int64, kind ItemKind, allKeys []string, seen map[string]struct{}) (met, unmet []string, err error) {
	introduced, err := s.store.IntroducedKeys(ctx, userID, kind)
	if err != nil {
		return nil, nil, fmt.Errorf("load introduced items: %w", err)
	}
	for _, k := range allKeys {
		if _, ok := seen[k]; ok {
			continue
		}
		if _, ok := introduced[k]; ok {
			met = append(met, k)
		} else {
			unmet = append(unmet, k)
		}
	}
	return met, unmet, nil
}

func (s *Scheduler) introduceOne(ctx context.Context, userID int64, kind ItemKind, keys []string, now time.Time) (string, error) {
	key := s.pickIntro(kind, keys)
	ok, err := s.store.IntroduceItem(ctx, userID, kind, key, now)
	if err != nil {
		return "", fmt.Errorf("introduce item: %w", err)
	}
	if !ok {
		return "", nil
	}
	return key, nil
}

func (s *Scheduler) startExtra(ctx context.Context, userID int64, kind ItemKind, keys []string, now time.Time) (string, error) {
	left, err := s.extraLeft(ctx, userID, kind, now)
	if err != nil || left == 0 {
		return "", err
	}
	return s.pickIntro(kind, keys), nil
}

func (s *Scheduler) extraLeft(ctx context.Context, userID int64, kind ItemKind, now time.Time) (int, error) {
	plan, err := s.store.DailyPlan(ctx, userID, now)
	if err != nil {
		return 0, fmt.Errorf("load daily plan: %w", err)
	}
	if plan.LimitToday() == 0 {
		return 0, nil
	}
	started, err := s.startedToday(ctx, userID, now, func(a AnswerRecord) bool {
		return a.ItemKind == kind && !s.policy.RolloutDirections[kind][a.Direction]
	})
	return max(s.policy.ExtraDailyStarts[kind]-started, 0), err
}

func keysIn(keys []string, set map[string]struct{}) []string {
	var out []string
	for _, k := range keys {
		if _, ok := set[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

func (s *Scheduler) rolloutLeft(ctx context.Context, userID int64, kind ItemKind, direction string, now time.Time) (bool, error) {
	if !s.policy.RolloutDirections[kind][direction] {
		return true, nil
	}
	started, err := s.startedToday(ctx, userID, now, func(a AnswerRecord) bool {
		return a.ItemKind == kind && a.Direction == direction
	})
	if err != nil {
		return false, err
	}
	return started < s.policy.RolloutDailyStarts, nil
}

func (s *Scheduler) startedToday(ctx context.Context, userID int64, now time.Time, counts func(AnswerRecord) bool) (int, error) {
	local, err := s.learnerTime(ctx, userID, now)
	if err != nil {
		return 0, err
	}
	answers, err := s.AnswersSince(ctx, userID, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location()))
	if err != nil {
		return 0, fmt.Errorf("load today's answers: %w", err)
	}
	started := make(map[string]bool)
	for _, a := range answers {
		if a.IsNew && counts(a) {
			started[a.ItemKey] = true
		}
	}
	return len(started), nil
}

func (s *Scheduler) pickIntro(kind ItemKind, keys []string) string {
	if s.policy.OrderedKinds[kind] {
		return keys[0]
	}
	return keys[s.randIntN(len(keys))]
}

func (s *Scheduler) pickSeen(allKeys []string, seen map[string]struct{}) string {
	candidates := make([]string, 0, len(seen))
	for _, k := range allKeys {
		if _, ok := seen[k]; ok {
			candidates = append(candidates, k)
		}
	}
	if len(candidates) == 0 {
		return ""
	}
	return candidates[s.randIntN(len(candidates))]
}

type DueItem struct {
	Kind      ItemKind
	Direction string
	ItemKey   string
}

func (s *Scheduler) NextDue(ctx context.Context, userID int64, now time.Time) (DueItem, bool, error) {
	return s.NextDueWhere(ctx, userID, now, func(DueItem) (bool, error) { return true, nil })
}

// NextDueWhere returns the most overdue card that resolves accepts, skipping cards of
// items the app no longer has. An error from resolves ends the scan. excluded applies
// to this call only.
func (s *Scheduler) NextDueWhere(ctx context.Context, userID int64, now time.Time, resolves func(DueItem) (bool, error), excluded ...DueItem) (DueItem, bool, error) {
	if !s.ready() || resolves == nil {
		return DueItem{}, false, nil
	}
	skipped := make(map[DueItem]bool, len(excluded))
	for _, item := range excluded {
		skipped[item] = true
	}
	known := s.knownItems(ctx, userID)
	for limit := dueAcrossKindsLimit + len(skipped); ; limit *= 2 {
		due, err := s.store.DueAcrossKinds(ctx, userID, now, limit)
		if err != nil {
			return DueItem{}, false, fmt.Errorf("load due items: %w", err)
		}
		for _, p := range due {
			item := DueItem{Kind: p.ItemKind, Direction: p.Direction, ItemKey: p.ItemKey}
			if known(item) {
				continue
			}
			if skipped[item] {
				continue
			}
			ok, err := resolves(item)
			if err != nil {
				return DueItem{}, false, fmt.Errorf("check a due %s item: %w", item.Kind, err)
			}
			if ok {
				return item, true, nil
			}
		}
		if len(due) < limit {
			return DueItem{}, false, nil
		}
	}
}

func (s *Scheduler) knownItems(ctx context.Context, userID int64) func(DueItem) bool {
	var marks map[string]string
	fetched := false
	return func(item DueItem) bool {
		if !s.policy.MarkedKinds[item.Kind] {
			return false
		}
		if !fetched {
			marks = s.marks(ctx, userID)
			fetched = true
		}
		return marks[item.ItemKey] == MarkKnown
	}
}

func (s *Scheduler) DueCounts(ctx context.Context, userID int64, now time.Time, resolves func(DueItem) (bool, error)) (map[ItemKind]int, error) {
	if !s.ready() {
		return nil, nil
	}
	cards, err := s.askableDue(ctx, userID, now, resolves)
	if err != nil {
		return nil, err
	}
	counts := map[ItemKind]int{}
	for _, p := range cards {
		counts[p.ItemKind]++
	}
	return counts, nil
}

func (s *Scheduler) Forecast(ctx context.Context, userID int64, now time.Time, days int, resolves func(DueItem) (bool, error)) ([]ForecastDay, error) {
	if !s.ready() {
		return nil, nil
	}
	if days <= 0 {
		return []ForecastDay{}, nil
	}
	midnight := func(day int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+day, 0, 0, 0, 0, now.Location())
	}
	cards, err := s.askableDue(ctx, userID, midnight(days), resolves)
	if err != nil {
		return nil, err
	}
	forecast := make([]ForecastDay, days)
	next := 0
	for day := range forecast {
		forecast[day].Date = midnight(day).Format(time.DateOnly)
		for end := midnight(day + 1); next < len(cards) && cards[next].DueAt.Before(end); next++ {
			forecast[day].DueCount++
		}
	}
	return forecast, nil
}

func (s *Scheduler) askableDue(ctx context.Context, userID int64, until time.Time, resolves func(DueItem) (bool, error)) ([]Progress, error) {
	due, err := s.store.DueAcrossKinds(ctx, userID, until, math.MaxInt)
	if err != nil {
		return nil, fmt.Errorf("load due items: %w", err)
	}
	known := s.knownItems(ctx, userID)
	kept := due[:0]
	for _, p := range due {
		item := DueItem{Kind: p.ItemKind, Direction: p.Direction, ItemKey: p.ItemKey}
		if known(item) {
			continue
		}
		ok, err := resolves(item)
		if err != nil {
			return nil, fmt.Errorf("check a due %s item: %w", item.Kind, err)
		}
		if ok {
			kept = append(kept, p)
		}
	}
	return kept, nil
}

func (s *Scheduler) randFloat64() float64 {
	s.rngMu.Lock()
	defer s.rngMu.Unlock()
	return s.rng.Float64()
}

func (s *Scheduler) randIntN(n int) int {
	s.rngMu.Lock()
	defer s.rngMu.Unlock()
	return s.rng.IntN(n)
}

// RecordAnswer saves one answer and marks the day as active. Correct extra practice
// before the card is due does not move it; a miss does. An attempt with a request ID
// needs a store that implements AnswerRecorder, or nothing is saved and the error is
// errors.ErrUnsupported.
func (s *Scheduler) RecordAnswer(ctx context.Context, userID int64, kind ItemKind, direction, itemKey string, correct bool, mode InputMode, now time.Time, attempt AnswerAttempt) error {
	if !s.ready() {
		return nil
	}
	card := Progress{UserID: userID, ItemKind: kind, Direction: direction, ItemKey: itemKey}
	var fingerprint string
	recorder, _ := s.store.(AnswerRecorder)
	if attempt.ID != "" {
		if recorder == nil {
			return fmt.Errorf("record answer with request ID: %w", errors.ErrUnsupported)
		}
		fingerprint = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q:%q:%q:%t:%d:%q", card.ItemKind, card.Direction, card.ItemKey, correct, mode, attempt.Picked)))
		found, err := recorder.AnswerRecorded(ctx, card.UserID, attempt.ID, fingerprint)
		if err != nil || found {
			return err
		}
	}
	for range maxAnswerAttempts {
		err := s.saveAnswer(ctx, recorder, card, correct, mode, now, attempt, fingerprint)
		if errors.Is(err, ErrStaleProgress) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.recordActivityDay(ctx, card.UserID, now); err != nil {
			slog.WarnContext(ctx, "failed to record an activity day", "user_id", card.UserID, "error", err)
		}
		return nil
	}
	return fmt.Errorf("record answer after %d attempts: %w", maxAnswerAttempts, ErrStaleProgress)
}

func (s *Scheduler) recordActivityDay(ctx context.Context, userID int64, now time.Time) error {
	local, zoneErr := s.learnerTime(ctx, userID, now)
	return errors.Join(zoneErr, s.store.RecordActivityDay(ctx, userID, local))
}

func (s *Scheduler) learnerTime(ctx context.Context, userID int64, now time.Time) (time.Time, error) {
	plan, err := s.store.DailyPlan(ctx, userID, now)
	if err != nil {
		return now, fmt.Errorf("load daily plan: %w", err)
	}
	loc, err := ParseTimezone(plan.Timezone)
	if err != nil {
		return now, err
	}
	return now.In(loc), nil
}

func (s *Scheduler) saveAnswer(ctx context.Context, recorder AnswerRecorder, card Progress, correct bool, mode InputMode, now time.Time, attempt AnswerAttempt, fingerprint string) error {
	prev, ok, err := s.store.Get(ctx, card.UserID, card.ItemKind, card.Direction, card.ItemKey)
	if err != nil {
		return err
	}
	if !ok {
		prev = card
	} else if now.Before(prev.LastSeen) {
		// why: concurrent submissions can commit in the opposite order to their arrival; never move a card backwards in time
		now = prev.LastSeen
	}
	if ok && correct && prev.DueAt.After(now) {
		if recorder != nil {
			return recorder.RecordPractice(ctx, prev, mode, now, attempt.ID, fingerprint)
		}
		return nil
	}
	var next Progress
	switch {
	case s.policy.SelfRatedKinds[card.ItemKind]:
		next, err = AdvanceShadow(prev, attempt.Picked, now)
	case attempt.Untaught && correct && !ok:
		next, err = AdvanceKnown(prev, now)
	default:
		next, err = Advance(prev, correct, now)
	}
	if err != nil {
		return err
	}
	if !correct {
		next = s.restIfStuck(ctx, prev, next, now)
	}
	if recorder != nil {
		return recorder.RecordAnswerOnce(ctx, prev, next, correct, mode, !ok, attempt.ID, fingerprint)
	}
	return s.store.Upsert(ctx, next)
}

func (s *Scheduler) restIfStuck(ctx context.Context, prev, next Progress, now time.Time) Progress {
	rule := s.policy.Rest
	store, ok := s.store.(RestStore)
	if !ok || rule.MissedDays <= 0 || rule.Never[next.ItemKind] {
		return next
	}
	if prev.RestedUntil.After(now) {
		next.DueAt = prev.RestedUntil
		return next
	}
	since := now.Add(-rule.Window)
	if prev.RestedUntil.After(since) {
		since = prev.RestedUntil
	}
	misses, err := store.MissesSince(ctx, next.UserID, next.ItemKind, next.Direction, next.ItemKey, since)
	if err != nil {
		slog.WarnContext(ctx, "failed to load earlier misses; the card gets no rest", "user_id", next.UserID, "error", err)
		return next
	}
	if len(misses)+1 < rule.MissedDays {
		return next
	}
	local, err := s.learnerTime(ctx, next.UserID, now)
	if err != nil {
		slog.WarnContext(ctx, "failed to read the learner's zone; counting missed days in the server's", "user_id", next.UserID, "error", err)
	}
	days := map[string]bool{local.Format(time.DateOnly): true}
	for _, at := range misses {
		days[at.In(local.Location()).Format(time.DateOnly)] = true
	}
	if len(days) >= rule.MissedDays {
		next.RestedUntil = now.Add(rule.For)
		next.DueAt = next.RestedUntil
	}
	return next
}

func (s *Scheduler) AnswersSince(ctx context.Context, userID int64, since time.Time) ([]AnswerRecord, error) {
	if !s.ready() {
		return nil, nil
	}
	history, ok := s.store.(AnswerHistory)
	if !ok {
		return nil, nil
	}
	return history.AnswersSince(ctx, userID, since)
}

func (s *Scheduler) DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]DailyAnswerCount, error) {
	if days <= 0 {
		return nil, nil
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	start := today.AddDate(0, 0, -(days - 1))
	answers, err := s.AnswersSince(ctx, userID, start)
	if err != nil {
		return nil, err
	}

	out := make([]DailyAnswerCount, days)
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

// why: LoadLocation silently maps "" and "Local" to UTC and the server zone, neither of which the user chose
func ParseTimezone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, fmt.Errorf("timezone %q is not an IANA zone name", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("unknown timezone %q: %w", name, err)
	}
	return loc, nil
}
