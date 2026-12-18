package practice

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// dueWeight and newWeight set the odds NextKey rolls between the due/new/seen buckets;
// the remaining 0.15 goes to the seen bucket. A bucket with nothing to offer falls
// through to the others, so a drill only runs dry when nothing at all is eligible.
const (
	dueWeight = 0.60
	newWeight = 0.25
)

// dueScanLimit bounds how many due rows pickDue reads before intersecting the caller's pool.
// It exceeds the largest practice set (~1300 vocab words), so the most overdue item is never missed.
const dueScanLimit = 2000

// dueAcrossKindsLimit bounds how many rows NextDue requests. Rows behind the head matter because the
// head key may no longer resolve in any drill pool (stale progress after a data change).
const dueAcrossKindsLimit = 10

// Scheduler picks which item to quiz next, biasing toward due and never-seen items over pure chance.
// A nil Scheduler (or nil repository) falls back to uniform random selection, so quizzes work without a database.
type Scheduler struct {
	repo domain.ProgressRepository
	rng  *rand.Rand
	// rngMu guards rng: *rand.Rand is not safe for concurrent use, and one
	// Scheduler serves every request goroutine via the Picker constructors.
	rngMu sync.Mutex
}

// NewScheduler builds a Scheduler backed by repo.
func NewScheduler(repo domain.ProgressRepository) *Scheduler {
	return newSchedulerWithRand(repo, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
}

// newSchedulerWithRand is the test seam for injecting a deterministic source.
func newSchedulerWithRand(repo domain.ProgressRepository, rng *rand.Rand) *Scheduler {
	return &Scheduler{repo: repo, rng: rng}
}

// marks returns the user's word marks, degrading to no marks on error so a
// marks hiccup never blocks practice selection. The caller must ensure
// s.repo is non-nil.
func (s *Scheduler) marks(ctx context.Context, userID int64) map[string]string {
	marks, err := s.repo.MarksFor(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load word marks; picking without them", "error", err)
		return nil
	}
	return marks
}

// NextKey returns the ItemKey to quiz next from the caller's filtered pool, or ""
// when nothing in it is eligible: nothing is due or was seen before in direction,
// and the daily plan has no new-item slot left. direction scopes due/seen lookups.
// Vocabulary pools additionally honor word marks: known-marked keys are removed
// from selection entirely, weak-marked keys get extra due-bucket weight.
func (s *Scheduler) NextKey(ctx context.Context, userID int64, kind domain.ItemKind, direction string, allKeys []string, now time.Time) string {
	if len(allKeys) == 0 {
		return ""
	}
	if s == nil || s.repo == nil {
		return allKeys[rand.IntN(len(allKeys))]
	}

	// Marks only exist for vocabulary; other kinds keep their pools untouched.
	var weak map[string]struct{}
	if domain.KnownExcludes(kind) {
		marks := s.marks(ctx, userID)
		kept := make([]string, 0, len(allKeys))
		for _, k := range allKeys {
			switch marks[k] {
			case domain.MarkKnown:
				continue
			case domain.MarkWeak:
				if weak == nil {
					weak = make(map[string]struct{})
				}
				weak[k] = struct{}{}
			}
			kept = append(kept, k)
		}
		if len(kept) == 0 {
			return ""
		}
		allKeys = kept
	}

	allowed := make(map[string]struct{}, len(allKeys))
	for _, k := range allKeys {
		allowed[k] = struct{}{}
	}
	seen, err := s.repo.SeenKeys(ctx, userID, kind, direction)
	if err != nil {
		return ""
	}

	due := func() (string, bool) { return s.pickDue(ctx, userID, kind, direction, allowed, weak, now) }
	fresh := func() (string, bool) { return s.pickNew(ctx, userID, kind, direction, allKeys, seen, now) }
	again := func() (string, bool) { return s.pickSeen(allKeys, seen) }
	var order [3]func() (string, bool)
	switch roll := s.randFloat64(); {
	case roll < dueWeight:
		order = [3]func() (string, bool){due, fresh, again}
	case roll < dueWeight+newWeight:
		order = [3]func() (string, bool){fresh, again, due}
	default:
		order = [3]func() (string, bool){again, due, fresh}
	}
	for _, pick := range order {
		if key, ok := pick(); ok {
			return key
		}
	}
	return ""
}

// pickDue returns the most overdue item in direction that also sits in allowed (repo.Due spans
// the whole kind). ok=false on repository error or no overlap. When any due candidate is
// weak-marked, domain.SelectionWeight's priority makes weak keys likelier among the due peers;
// otherwise the most overdue row wins outright.
func (s *Scheduler) pickDue(ctx context.Context, userID int64, kind domain.ItemKind, direction string, allowed, weak map[string]struct{}, now time.Time) (string, bool) {
	due, err := s.repo.Due(ctx, userID, kind, direction, now, dueScanLimit)
	if err != nil {
		return "", false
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
		return "", false
	}
	if !anyWeak || len(candidates) == 1 {
		return candidates[0], true
	}
	total := 0.0
	for _, k := range candidates {
		total += domain.SelectionWeight(1, weakMark(weak, k))
	}
	r := s.randFloat64() * total
	for _, k := range candidates {
		r -= domain.SelectionWeight(1, weakMark(weak, k))
		if r < 0 {
			return k, true
		}
	}
	return candidates[len(candidates)-1], true
}

// weakMark reports the mark pickDue weights an item by: MarkWeak for keys in
// weak, unmarked otherwise (known keys never reach here — filtered upstream).
func weakMark(weak map[string]struct{}, key string) string {
	if _, ok := weak[key]; ok {
		return domain.MarkWeak
	}
	return ""
}

// pickNew returns an item never answered in this direction. An item the learner
// already met (another direction, or reserved earlier) costs no daily slot and
// goes first, unless the direction rolls out gradually and today's starts are
// spent; otherwise one unseen item must win a slot from the daily plan.
// Kana follow the pool's table order (あいうえお before dakuon, yoon and loanword
// sounds) because beginners learn them in that sequence; other kinds pick at random.
// ok=false on repository error, when every item is seen, or when no slot is left.
func (s *Scheduler) pickNew(ctx context.Context, userID int64, kind domain.ItemKind, direction string, allKeys []string, seen map[string]struct{}, now time.Time) (string, bool) {
	introduced, err := s.repo.IntroducedKeys(ctx, userID, kind)
	if err != nil {
		return "", false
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
	if len(met) > 0 && s.rolloutLeft(ctx, userID, kind, direction, now) {
		return s.pickIntro(kind, met), true
	}
	if len(unmet) == 0 {
		return "", false
	}
	key := s.pickIntro(kind, unmet)
	if ok, err := s.repo.IntroduceItem(ctx, userID, kind, key, now); err != nil || !ok {
		return "", false
	}
	return key, true
}

// rolloutDirections are directions added to items the learner may already
// know by the hundred. Met items start in them for free, so without a limit
// the first day would start every one at once and flood the reviews after it.
var rolloutDirections = map[domain.ItemKind]map[string]bool{
	domain.ItemVocab: {string(domain.WordListeningWord): true},
}

// rolloutDailyStarts is how many met items a rollout direction may start in
// one learner-local day, on top of the daily plan's new items.
const rolloutDailyStarts = 10

// rolloutLeft reports whether direction may start one more met item today.
// Directions that do not roll out always may. Starts are counted from the
// answer history, so a repository without history never limits them.
func (s *Scheduler) rolloutLeft(ctx context.Context, userID int64, kind domain.ItemKind, direction string, now time.Time) bool {
	if !rolloutDirections[kind][direction] {
		return true
	}
	plan, err := s.repo.DailyPlan(ctx, userID, now)
	if err != nil {
		return false
	}
	loc, err := domain.ParseTimezone(plan.Timezone)
	if err != nil {
		return false
	}
	local := now.In(loc)
	answers, err := s.AnswersSince(ctx, userID, time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc))
	if err != nil {
		return false
	}
	started := make(map[string]bool)
	for _, a := range answers {
		if a.IsNew && a.ItemKind == kind && a.Direction == direction {
			started[a.ItemKey] = true
		}
	}
	return len(started) < rolloutDailyStarts
}

func (s *Scheduler) pickIntro(kind domain.ItemKind, keys []string) string {
	if kind == domain.ItemKana {
		return keys[0]
	}
	return keys[s.randIntN(len(keys))]
}

// pickSeen returns a uniformly random item already answered in this direction:
// extra practice that never introduces anything new.
func (s *Scheduler) pickSeen(allKeys []string, seen map[string]struct{}) (string, bool) {
	candidates := make([]string, 0, len(seen))
	for _, k := range allKeys {
		if _, ok := seen[k]; ok {
			candidates = append(candidates, k)
		}
	}
	if len(candidates) == 0 {
		return "", false
	}
	return candidates[s.randIntN(len(candidates))], true
}

// DueItem identifies one (kind, direction, item) triple picked for the mixed 今日の復習 queue.
// Direction carries the same raw drill-specific string NextKey and RecordAnswer take.
type DueItem struct {
	Kind      domain.ItemKind
	Direction string
	ItemKey   string
}

// NextDue returns the single most-overdue item across every drill and direction, the entry point for 今日の復習.
// ok=false means nothing is due, never a random substitute (unlike NextKey, there is no pool to draw from).
func (s *Scheduler) NextDue(ctx context.Context, userID int64, now time.Time) (DueItem, bool) {
	return s.NextDueWhere(ctx, userID, now, func(DueItem) bool { return true })
}

// NextDueWhere returns the most-overdue row for which resolves reports true, scanning at most
// an initial dueAcrossKindsLimit window, expanding past stale or excluded rows.
// Exclusions apply only to this round and never change the learner's progress.
func (s *Scheduler) NextDueWhere(ctx context.Context, userID int64, now time.Time, resolves func(DueItem) bool, excluded ...DueItem) (DueItem, bool) {
	if s == nil || s.repo == nil || resolves == nil {
		return DueItem{}, false
	}
	skipped := make(map[DueItem]bool, len(excluded))
	for _, item := range excluded {
		skipped[item] = true
	}
	// already ordered due_at ASC — DueAcrossKinds' contract
	// Known vocab marks skip the row; weak marks keep normal ordering because a
	// weak item was reset to due-immediately when marked (no extra boost).
	var marks map[string]string
	fetched := false
	for limit := dueAcrossKindsLimit + len(skipped); ; limit *= 2 {
		due, err := s.repo.DueAcrossKinds(ctx, userID, now, limit)
		if err != nil {
			return DueItem{}, false
		}
		for _, p := range due {
			if domain.KnownExcludes(p.ItemKind) && !fetched {
				marks = s.marks(ctx, userID)
				fetched = true
			}
			if domain.KnownExcludes(p.ItemKind) && marks[p.ItemKey] == domain.MarkKnown {
				continue
			}
			item := DueItem{Kind: p.ItemKind, Direction: p.Direction, ItemKey: p.ItemKey}
			if !skipped[item] && resolves(item) {
				return item, true
			}
		}
		if len(due) < limit {
			return DueItem{}, false
		}
	}
}

// randFloat64 and randIntN serialize access to rng so concurrent request
// goroutines never touch the shared *rand.Rand state at the same time.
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

// RecordAnswer updates FSRS progress for one answer (see domain.Advance).
// Correct extra practice before the scheduled time cannot graduate a learning
// step or move a review further away. A miss still triggers relearning.
func (s *Scheduler) RecordAnswer(ctx context.Context, userID int64, kind domain.ItemKind, direction, itemKey string, correct bool, mode domain.InputMode, now time.Time, attempts ...domain.AnswerAttempt) error {
	if s == nil || s.repo == nil {
		return nil
	}
	var requestID, fingerprint string
	var picked string
	if len(attempts) > 0 {
		requestID, picked = attempts[0].ID, attempts[0].Picked
	}
	if requestID != "" {
		fingerprint = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q:%q:%q:%t:%d:%q", kind, direction, itemKey, correct, mode, picked)))
		if receipts, ok := s.repo.(interface {
			AnswerRecorded(context.Context, int64, string, string) (bool, error)
		}); ok {
			found, err := receipts.AnswerRecorded(ctx, userID, requestID, fingerprint)
			if err != nil {
				return err
			}
			if found {
				return nil
			}
		}
	}
	prev, ok, err := s.repo.Get(ctx, userID, kind, direction, itemKey)
	if err != nil {
		return err
	}
	if !ok {
		prev = domain.Progress{UserID: userID, ItemKind: kind, ItemKey: itemKey, Direction: direction}
	}
	if ok && correct && prev.DueAt.After(now) {
		if recorder, ok := s.repo.(interface {
			RecordPractice(context.Context, domain.Progress, domain.InputMode, time.Time, string, string) error
		}); ok {
			if err := recorder.RecordPractice(ctx, prev, mode, now, requestID, fingerprint); err != nil {
				return err
			}
		}
		_ = s.repo.RecordActivityDay(ctx, userID, now)
		return nil
	}
	isNew := !ok
	var next domain.Progress
	if kind == domain.ItemShadow {
		next, err = domain.AdvanceShadow(prev, picked, now)
	} else {
		next, err = domain.Advance(prev, correct, now)
	}
	if err != nil {
		return err
	}
	if recorder, ok := s.repo.(interface {
		RecordAnswerOnce(context.Context, domain.Progress, domain.Progress, bool, domain.InputMode, bool, string, string) error
	}); ok && requestID != "" {
		if err := recorder.RecordAnswerOnce(ctx, prev, next, correct, mode, isNew, requestID, fingerprint); err != nil {
			return err
		}
	} else if recorder, ok := s.repo.(interface {
		RecordAnswer(context.Context, domain.Progress, domain.Progress, bool, domain.InputMode, bool) error
	}); ok {
		if err := recorder.RecordAnswer(ctx, prev, next, correct, mode, isNew); err != nil {
			return err
		}
	} else if err := s.repo.Upsert(ctx, next); err != nil {
		return err
	}
	// Best-effort: mark the answer's local calendar day as active. The
	// repo formats the day in the time's own location, and its PK upsert
	// keeps same-day repeats idempotent. A failure here is scored-answer-
	// preserving: never propagate it.
	_ = s.repo.RecordActivityDay(ctx, userID, now)
	return nil
}

func (s *Scheduler) RecallReport(ctx context.Context, userID int64, now time.Time) (domain.RecallReport, error) {
	if s == nil || s.repo == nil {
		return domain.RecallReport{}, nil
	}
	if repo, ok := s.repo.(interface {
		RecallReport(context.Context, int64, time.Time) (domain.RecallReport, error)
	}); ok {
		return repo.RecallReport(ctx, userID, now)
	}
	return domain.RecallReport{}, nil
}

// Stats summarizes overall progress for one item kind, for the stats view.
// A nil Scheduler returns zeros, so a missing database degrades to all-zero figures.
func (s *Scheduler) Stats(ctx context.Context, userID int64, kind domain.ItemKind, now time.Time) (domain.ProgressStats, error) {
	if s == nil || s.repo == nil {
		return domain.ProgressStats{}, nil
	}
	return s.repo.Stats(ctx, userID, kind, now)
}

// LearnedKeys returns the ItemKeys whose every direction is in review for the kind, so a progress bar
// scopes its "have" count to the caller's current practice set rather than the kind's entire pool.
// A nil Scheduler returns nil and no error.
func (s *Scheduler) LearnedKeys(ctx context.Context, userID int64, kind domain.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedKeys(ctx, userID, kind)
}

// IntroducedKeys returns the ItemKeys of kind the learner has met: answered in any
// direction, or reserved as a new item by the daily plan. A nil Scheduler returns nil.
func (s *Scheduler) IntroducedKeys(ctx context.Context, userID int64, kind domain.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.IntroducedKeys(ctx, userID, kind)
}

// RetrievabilityFor returns each ItemKey's highest retrievability across every direction, for the
// browse list. A nil Scheduler returns nil and no error.
func (s *Scheduler) RetrievabilityFor(ctx context.Context, userID int64, kind domain.ItemKind, now time.Time) (map[string]float64, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.RetrievabilityFor(ctx, userID, kind, now)
}

// ItemProgress returns every direction's progress row for one item, for the
// browse detail page. A nil Scheduler returns nil and no error.
func (s *Scheduler) ItemProgress(ctx context.Context, userID int64, kind domain.ItemKind, itemKey string) ([]domain.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ItemProgress(ctx, userID, kind, itemKey)
}

// MarksFor returns the learner's word marks keyed by item key, degrading to
// no marks on error like the internal marks helper. A nil Scheduler returns nil.
func (s *Scheduler) MarksFor(ctx context.Context, userID int64) map[string]string {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.marks(ctx, userID)
}

// Mark, Unmark, and ApplyMarkWithResets are the mark write path. Unlike the
// read helpers they never nil-degrade: a write that silently vanished would
// report success the learner cannot verify, so a nil Scheduler or repository
// surfaces as an error and the caller answers 500.
func (s *Scheduler) Mark(ctx context.Context, userID int64, itemKey, mark string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: mark write without repository")
	}
	return s.repo.Mark(ctx, userID, itemKey, mark)
}

func (s *Scheduler) Unmark(ctx context.Context, userID int64, itemKey string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: mark write without repository")
	}
	return s.repo.Unmark(ctx, userID, itemKey)
}

// ApplyMarkWithResets stores the mark and the progress resets in one transaction,
// so a weak mark never lands without its resets.
func (s *Scheduler) ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []domain.Progress) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: mark write without repository")
	}
	return s.repo.ApplyMarkWithResets(ctx, userID, itemKey, mark, resets)
}

// MostMissed returns up to limit items ordered by wrong-answer count descending,
// for the review view. A nil Scheduler returns nil and no error.
func (s *Scheduler) MostMissed(ctx context.Context, userID int64, kind domain.ItemKind, limit int) ([]domain.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.MostMissed(ctx, userID, kind, limit)
}

// DueCounts returns, per drill kind, its due-today count for the home cards.
// A nil Scheduler returns nil, so the home view omits figures instead of a misleading zero.
func (s *Scheduler) DueCounts(ctx context.Context, userID int64, now time.Time) (map[domain.ItemKind]int, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.DueCounts(ctx, userID, now)
}

// Streak returns the learner's current consecutive active-day count,
// anchored on the learner-local calendar day of now. A nil Scheduler
// returns 0, so a missing database degrades to "no streak".
func (s *Scheduler) Streak(ctx context.Context, userID int64, now time.Time) (int, error) {
	if s == nil || s.repo == nil {
		return 0, nil
	}
	return s.repo.Streak(ctx, userID, now)
}

// TouchedSince returns every progress row answered at or after since, newest
// first, for the daily digest. A nil Scheduler returns nil and no error.
func (s *Scheduler) TouchedSince(ctx context.Context, userID int64, since time.Time) ([]domain.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.TouchedSince(ctx, userID, since)
}

// Forecast returns due-item counts for each of the next days learner-local
// calendar days, the first bucket today with overdue folded in, for
// the stats page's bar chart. A nil Scheduler returns nil, so a missing
// database degrades to no chart instead of a misleading flat zero.
func (s *Scheduler) Forecast(ctx context.Context, userID int64, now time.Time, days int) ([]domain.ForecastDay, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.Forecast(ctx, userID, now, days)
}

// ResetKind erases one drill's learning records. Like the mark writes it never
// nil-degrades: a reset that silently vanished would leave the learner believing
// the drill had restarted.
func (s *Scheduler) ResetKind(ctx context.Context, userID int64, kind domain.ItemKind) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: reset without repository")
	}
	return s.repo.ResetKind(ctx, userID, kind)
}

// PurgeGuestProgress removes guest-namespace progress older than before,
// invoked by the session janitor on each tick.
func (s *Scheduler) PurgeGuestProgress(ctx context.Context, before time.Time) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.DeleteGuestProgressBefore(ctx, before)
}

// KanaPicker returns a CorrectPickFunc asking the scheduler which kana to
// quiz next, for Quiz.Generate's optional picker argument. The pool's order is
// the teaching order new kana are introduced in (see NewQuiz).
func (s *Scheduler) KanaPicker(ctx context.Context, userID int64, direction domain.Direction, now time.Time, modes ...domain.Mode) CorrectPickFunc {
	mode := domain.ModeHiragana
	if len(modes) > 0 {
		mode = modes[0]
	}
	return func(pool []domain.Kana) int {
		keys := make([]string, len(pool))
		for i, k := range pool {
			keys[i] = k.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), keys, now))
	}
}

// WordPicker returns a WordPickFunc asking the scheduler which word to quiz next,
// for WordQuiz.Generate's picker argument, scoped like KanaPicker's direction.
func (s *Scheduler) WordPicker(ctx context.Context, userID int64, direction domain.WordDirection, now time.Time) WordPickFunc {
	return func(pool []domain.Word) int {
		keys := make([]string, len(pool))
		for i, w := range pool {
			keys[i] = w.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemVocab, string(direction), keys, now))
	}
}

// VerbPicker returns a WordPickFunc asking the scheduler which verb to quiz next, for VerbQuiz.Generate.
// It reuses WordPickFunc (same []domain.Word pool) and threads domain.ItemVerb, so verb progress keeps separate boxes.
func (s *Scheduler) VerbPicker(ctx context.Context, userID int64, form domain.VerbForm, now time.Time) WordPickFunc {
	return func(pool []domain.Word) int {
		keys := make([]string, len(pool))
		for i, w := range pool {
			keys[i] = w.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemVerb, string(form), keys, now))
	}
}

// AdjectivePicker returns a WordPickFunc asking the scheduler which adjective to quiz next, for
// AdjectiveQuiz.Generate. Each form is its own direction under domain.ItemAdjective.
func (s *Scheduler) AdjectivePicker(ctx context.Context, userID int64, form domain.AdjForm, now time.Time) WordPickFunc {
	return func(pool []domain.Word) int {
		keys := make([]string, len(pool))
		for i, w := range pool {
			keys[i] = w.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemAdjective, string(form), keys, now))
	}
}

// ParticlePicker returns a ParticlePickFunc asking the scheduler which sentence to quiz next, for ParticleQuiz.Generate.
// The drill has a single direction, so there is no direction axis here.
func (s *Scheduler) ParticlePicker(ctx context.Context, userID int64, now time.Time) ParticlePickFunc {
	return func(pool []domain.ParticleSentence) int {
		keys := make([]string, len(pool))
		for i, p := range pool {
			keys[i] = p.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemParticle, domain.ParticleFill, keys, now))
	}
}

// ClozePicker returns a ClozePickFunc asking the scheduler which sentence to quiz next, for ClozeQuiz.Generate.
// The drill has a single direction, like the particle drill.
func (s *Scheduler) ClozePicker(ctx context.Context, userID int64, now time.Time) ClozePickFunc {
	return func(pool []domain.ClozeSentence) int {
		keys := make([]string, len(pool))
		for i, c := range pool {
			keys[i] = c.ItemKey()
		}
		return indexOfKey(keys, s.NextKey(ctx, userID, domain.ItemCloze, domain.ClozeFill, keys, now))
	}
}

// indexOfKey returns the index of key within keys, or -1 if absent; a planned
// generator reports -1 as "nothing eligible".
func indexOfKey(keys []string, key string) int {
	if key == "" {
		return -1
	}
	for i, k := range keys {
		if k == key {
			return i
		}
	}
	return -1
}

// VocabFilter returns a WordFilter dropping known-marked vocab words, mirroring
// NextKey's marks rule: known keys vanish, weak keys stay. Marks are fetched
// once per call; a nil Scheduler/repo returns nil (no filter), and a marks
// lookup error degrades to an unfiltered pool like NextKey does. Filters must
// be applied where the quiz pool is built — Generate's widening fallbacks would
// otherwise resurrect filtered-out words.
func (s *Scheduler) VocabFilter(ctx context.Context, userID int64) WordFilter {
	if s == nil || s.repo == nil {
		return nil
	}
	marks := s.marks(ctx, userID)
	return func(pool []domain.Word) []domain.Word {
		kept := make([]domain.Word, 0, len(pool))
		for _, w := range pool {
			if marks[w.ItemKey()] == domain.MarkKnown {
				continue
			}
			kept = append(kept, w)
		}
		return kept
	}
}

// ShadowDue returns only reader cards. Ordinary quizzes cannot present recordings.
func (s *Scheduler) ShadowDue(ctx context.Context, userID int64, now time.Time) ([]domain.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("shadowing progress unavailable")
	}
	return s.repo.Due(ctx, userID, domain.ItemShadow, "repeat", now, dueScanLimit)
}
