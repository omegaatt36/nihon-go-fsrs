package study

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"time"
)

// dueWeight and newWeight set the odds NextKey rolls between the due/new/seen buckets;
// the remaining 0.15 goes to the seen bucket. A bucket with nothing to offer falls
// through to the others, so a drill only runs dry when nothing at all is eligible.
const (
	dueWeight = 0.60
	newWeight = 0.25
)

// DueScanLimit bounds how many due rows a pick reads before intersecting the caller's pool.
// It exceeds the largest practice set, so the most overdue item is never missed.
const DueScanLimit = 2000

// dueAcrossKindsLimit bounds how many rows NextDue requests. Rows behind the head matter because the
// head key may no longer resolve in any drill pool (stale progress after a data change).
const dueAcrossKindsLimit = 10

// maxAnswerAttempts bounds how often an answer is recomputed after another
// answer changed the same card.
const maxAnswerAttempts = 5

// Policy is what a study language adds to the shared scheduler. The zero
// value treats every kind alike: no marks, new items in random order and no
// daily limit on starting a new direction.
type Policy struct {
	// MarkedKinds are the kinds the learner's item marks apply to: an item
	// marked KnownMark is left out, one marked WeakMark is likelier among
	// the due items by WeakWeight, and one marked NextMark is introduced
	// before the other new items.
	MarkedKinds map[ItemKind]bool
	KnownMark   string
	WeakMark    string
	WeakWeight  float64
	NextMark    string
	// OrderedKinds introduce new items in the pool's order, a teaching
	// order, instead of at random.
	OrderedKinds map[ItemKind]bool
	// RolloutDirections are directions added to items the learner may already
	// know by the hundred. Met items start in them for free, so they start at
	// most RolloutDailyStarts a learner-local day, or the first day would
	// flood the reviews after it.
	RolloutDirections  map[ItemKind]map[string]bool
	RolloutDailyStarts int
	// SelfRatedKinds take an answer's Picked as an "again", "hard" or "good"
	// self-rating instead of right or wrong.
	SelfRatedKinds map[ItemKind]bool
	// Rest takes a card the learner keeps missing out of the queue for a while.
	Rest RestRule
}

// RestRule says when a card is stuck. A card missed on MissedDays different
// learner-local days within Window comes back only after For, so the days it
// would have taken go to cards that do stick. Misses from before an earlier
// rest do not count again. A zero MissedDays never rests a card.
type RestRule struct {
	MissedDays int
	Window     time.Duration
	For        time.Duration
	// Never names the kinds that always stay in the queue.
	Never map[ItemKind]bool
}

// SchedulerStore is what every Scheduler reads and writes. A store can offer
// more by also implementing AnswerRecorder, which keeps answers with request
// IDs exactly once, AnswerHistory, MarkReader or RestStore.
type SchedulerStore interface {
	CardStore
	QueueReader
	NewItemStore
}

// Scheduler picks which item to ask next, biased toward due and never-seen
// items over pure chance, and records answers. A nil Scheduler, or one without
// a store, picks at random and records nothing, so drills work without a
// database. It is safe for concurrent use.
type Scheduler struct {
	store  SchedulerStore
	policy Policy
	// rngMu guards rng: *rand.Rand is not safe for concurrent use.
	rngMu sync.Mutex
	rng   *rand.Rand
}

// SchedulerOption changes how NewScheduler builds a Scheduler.
type SchedulerOption func(*Scheduler)

// WithRand makes the scheduler draw its random choices from rng, so a test
// can repeat them.
func WithRand(rng *rand.Rand) SchedulerOption {
	return func(s *Scheduler) { s.rng = rng }
}

// NewScheduler builds a Scheduler over store with the study language's policy.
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

// marks returns the learner's marks, or none when the store keeps none. A
// failed read degrades to none too, so it never blocks practice.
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

// NextKey returns the ItemKey to ask next from the caller's pool, or "" when
// nothing in it is eligible: nothing is due or was seen before in direction,
// and the daily plan has no new-item slot left. direction scopes the due and
// seen lookups. For a marked kind, known items leave the pool, weak items weigh
// more among the due ones and items marked next lead the new ones. An error
// means that progress could not be read and nothing else was found, so "" does
// not say the pool is spent.
func (s *Scheduler) NextKey(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, now time.Time) (string, error) {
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
			case s.policy.KnownMark:
				continue
			case s.policy.WeakMark:
				if weak == nil {
					weak = make(map[string]struct{})
				}
				weak[k] = struct{}{}
			case s.policy.NextMark:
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

	due := func() (string, error) { return s.pickDue(ctx, userID, kind, direction, allowed, weak, now) }
	fresh := func() (string, error) { return s.pickNew(ctx, userID, kind, direction, allKeys, seen, next, now) }
	again := func() (string, error) { return s.pickSeen(allKeys, seen), nil }
	var order [3]func() (string, error)
	switch roll := s.randFloat64(); {
	case roll < dueWeight:
		order = [3]func() (string, error){due, fresh, again}
	case roll < dueWeight+newWeight:
		order = [3]func() (string, error){fresh, again, due}
	default:
		order = [3]func() (string, error){again, due, fresh}
	}
	var failed error
	for _, pick := range order {
		key, err := pick()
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

// pickDue returns the most overdue item in direction that also sits in
// allowed (Due spans the whole kind), or "" when none does. When any due
// candidate is weak, weak keys are likelier among their due peers; otherwise
// the most overdue row wins outright.
func (s *Scheduler) pickDue(ctx context.Context, userID int64, kind ItemKind, direction string, allowed, weak map[string]struct{}, now time.Time) (string, error) {
	due, err := s.store.Due(ctx, userID, kind, direction, now, DueScanLimit)
	if err != nil {
		return "", fmt.Errorf("load due items: %w", err)
	}
	var candidates []string
	anyWeak := false
	for _, p := range due { // already ordered due_at ASC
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

// pickNew returns an item never answered in this direction. An item the learner
// already met (another direction, or reserved earlier) costs no daily slot and
// goes first, unless the direction rolls out gradually and today's starts are
// spent; otherwise one unseen item must win a slot from the daily plan. An
// unseen item in next comes before both while a slot is left, and one already
// reserved comes before the other met items.
// It returns "" when every item is seen or no slot is left.
func (s *Scheduler) pickNew(ctx context.Context, userID int64, kind ItemKind, direction string, allKeys []string, seen, next map[string]struct{}, now time.Time) (string, error) {
	introduced, err := s.store.IntroducedKeys(ctx, userID, kind)
	if err != nil {
		return "", fmt.Errorf("load introduced items: %w", err)
	}
	var met, unmet []string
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
	if asked := keysIn(unmet, next); len(asked) > 0 {
		key, err := s.introduceOne(ctx, userID, kind, asked, now)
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
	return s.introduceOne(ctx, userID, kind, unmet, now)
}

// introduceOne picks one of keys to start and returns it once it has a slot
// from the daily plan, or "" when none is left.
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

// keysIn returns the keys that are in set, in their order.
func keysIn(keys []string, set map[string]struct{}) []string {
	var out []string
	for _, k := range keys {
		if _, ok := set[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

// rolloutLeft reports whether direction may start one more met item today.
// Directions that do not roll out always may. Starts are counted from the
// answer history, so a store without history never limits them.
func (s *Scheduler) rolloutLeft(ctx context.Context, userID int64, kind ItemKind, direction string, now time.Time) (bool, error) {
	if !s.policy.RolloutDirections[kind][direction] {
		return true, nil
	}
	local, err := s.learnerTime(ctx, userID, now)
	if err != nil {
		return false, err
	}
	answers, err := s.AnswersSince(ctx, userID, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location()))
	if err != nil {
		return false, fmt.Errorf("load today's answers: %w", err)
	}
	started := make(map[string]bool)
	for _, a := range answers {
		if a.IsNew && a.ItemKind == kind && a.Direction == direction {
			started[a.ItemKey] = true
		}
	}
	return len(started) < s.policy.RolloutDailyStarts, nil
}

func (s *Scheduler) pickIntro(kind ItemKind, keys []string) string {
	if s.policy.OrderedKinds[kind] {
		return keys[0]
	}
	return keys[s.randIntN(len(keys))]
}

// pickSeen returns a uniformly random item already answered in this direction:
// extra practice that never introduces anything new. It returns "" when none was.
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

// DueItem identifies one (kind, direction, item) triple picked for the mixed
// review queue. Direction carries the same drill-specific string NextKey and
// RecordAnswer take.
type DueItem struct {
	Kind      ItemKind
	Direction string
	ItemKey   string
}

// NextDue returns the single most overdue item across every drill and direction.
// An empty queue returns ok=false and a nil error. There is no random fallback.
func (s *Scheduler) NextDue(ctx context.Context, userID int64, now time.Time) (DueItem, bool, error) {
	return s.NextDueWhere(ctx, userID, now, func(DueItem) (bool, error) { return true, nil })
}

// NextDueWhere returns the most overdue row for which resolves reports true,
// scanning past stale or excluded rows. An error from resolves ends the scan:
// a row nobody could check is not a stale one. Exclusions apply only to this
// round and never change the learner's progress. A known item of a marked kind
// is skipped; a weak one keeps its place, as marking it weak already made it
// due.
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
		for _, p := range due { // already ordered due_at ASC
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

// knownItems reports which items the learner marked as known. The marks are read
// once, when an item of a marked kind first comes up.
func (s *Scheduler) knownItems(ctx context.Context, userID int64) func(DueItem) bool {
	var marks map[string]string
	fetched := false
	return func(item DueItem) bool {
		if s.policy.KnownMark == "" || !s.policy.MarkedKinds[item.Kind] {
			return false
		}
		if !fetched {
			marks = s.marks(ctx, userID)
			fetched = true
		}
		return marks[item.ItemKey] == s.policy.KnownMark
	}
}

// DueCounts counts, by kind, the cards due at now that NextDueWhere would hand
// out one after another with the same resolves. A kind with none is absent, and
// the map is nil without a store.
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

// Forecast counts the cards that come due on each of the next days, leaving out
// the ones DueCounts leaves out. The first day is today in now's location and
// holds everything overdue. It returns nil without a store.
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
	next := 0 // cards come in the order they fall due
	for day := range forecast {
		forecast[day].Date = midnight(day).Format(time.DateOnly)
		for end := midnight(day + 1); next < len(cards) && cards[next].DueAt.Before(end); next++ {
			forecast[day].DueCount++
		}
	}
	return forecast, nil
}

// askableDue returns every card due by until that the queue would ask, most
// overdue first.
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

// RecordAnswer updates FSRS progress for one answer (see Advance). Correct
// extra practice before the scheduled time cannot graduate a learning step or
// move a review further away; a miss still triggers relearning. An answer with
// a request ID needs a store that implements AnswerRecorder, or it returns
// errors.ErrUnsupported before any write. The answer also marks a day of
// practice on the calendar of the learner's daily plan zone. When another
// answer changed the card meanwhile, the answer is recomputed, up to
// maxAnswerAttempts times.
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
		// A streak failure cannot undo an answer that already committed.
		if err := s.recordActivityDay(ctx, card.UserID, now); err != nil {
			slog.WarnContext(ctx, "failed to record an activity day", "user_id", card.UserID, "error", err)
		}
		return nil
	}
	return fmt.Errorf("record answer after %d attempts: %w", maxAnswerAttempts, ErrStaleProgress)
}

// recordActivityDay marks the learner active on now's date in their own time
// zone. Without that zone it keeps now's date as given, since a day that is
// one off costs the learner less than a missing one.
func (s *Scheduler) recordActivityDay(ctx context.Context, userID int64, now time.Time) error {
	local, zoneErr := s.learnerTime(ctx, userID, now)
	return errors.Join(zoneErr, s.store.RecordActivityDay(ctx, userID, local))
}

// learnerTime is now in the time zone of the learner's daily plan, or
// unchanged beside the error when the zone cannot be read.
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
		// Concurrent submissions can commit in the opposite order to their arrival.
		now = prev.LastSeen
	}
	if ok && correct && prev.DueAt.After(now) {
		if recorder != nil {
			return recorder.RecordPractice(ctx, prev, mode, now, attempt.ID, fingerprint)
		}
		return nil
	}
	var next Progress
	if s.policy.SelfRatedKinds[card.ItemKind] {
		next, err = AdvanceShadow(prev, attempt.Picked, now)
	} else {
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

// restIfStuck puts next, the card after a miss, to rest when the policy's rule
// says so. A miss during a rest, from practice the learner chose, does not
// cut the rest short. A failed read only skips the rest, so it never costs
// the learner the answer.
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

// AnswersSince returns the answer history since since when the store keeps
// one. A store without history, or no store, yields no rows.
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

// DailyAnswers counts answers over the last days learner-local calendar days,
// oldest first, including days with no answers.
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

// ParseTimezone resolves an IANA zone name such as "Asia/Taipei". The empty
// string and "Local" are rejected: LoadLocation would quietly turn them into UTC
// and the server's zone, neither of which the user chose.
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
