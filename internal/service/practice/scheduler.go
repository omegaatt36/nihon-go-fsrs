package practice

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// japanesePolicy is what the Japanese app adds to the core scheduler.
var japanesePolicy = study.Policy{
	// Marks only exist for vocabulary; other kinds keep their pools untouched.
	MarkedKinds: map[study.ItemKind]bool{domain.ItemVocab: true},
	KnownMark:   domain.MarkKnown,
	WeakMark:    domain.MarkWeak,
	WeakWeight:  domain.WeakWeightFactor,
	NextMark:    domain.MarkNext,
	// Kana follow the pool's table order (あいうえお before dakuon, yoon and
	// loanword sounds) because beginners learn them in that sequence. The
	// on'yomi rules start with the ones that hold almost always.
	OrderedKinds: map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemOnyomi: true},
	// These kinds of listening were added after learners knew words and
	// sentences by the hundred.
	RolloutDirections: map[study.ItemKind]map[string]bool{
		domain.ItemVocab:      {string(domain.WordListeningWord): true},
		domain.ItemSentence:   {domain.SentenceListening: true},
		domain.ItemLessonWord: {domain.LessonWordListening: true},
	},
	RolloutDailyStarts: 10,
	SelfRatedKinds:     map[study.ItemKind]bool{domain.ItemShadow: true},
	Rest: study.RestRule{
		MissedDays: 5,
		Window:     30 * 24 * time.Hour,
		For:        14 * 24 * time.Hour,
		// Every word needs the kana, and in shadowing "again" is the learner's
		// own verdict on their voice.
		Never: map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemShadow: true},
	},
}

// Scheduler picks which item to quiz next with the core scheduler and the
// Japanese policy, and serves the progress reads the app shows. A nil
// Scheduler (or nil repository) falls back to uniform random selection, so
// quizzes work without a database.
type Scheduler struct {
	repo   ProgressRepository
	engine *study.Scheduler
}

// NewScheduler builds a Scheduler backed by repo.
func NewScheduler(repo ProgressRepository) *Scheduler {
	return &Scheduler{repo: repo, engine: study.NewScheduler(repo, japanesePolicy)}
}

// newSchedulerWithRand is the test seam for injecting a deterministic source.
func newSchedulerWithRand(repo ProgressRepository, rng *rand.Rand) *Scheduler {
	return &Scheduler{repo: repo, engine: study.NewScheduler(repo, japanesePolicy, study.WithRand(rng))}
}

func (s *Scheduler) core() *study.Scheduler {
	if s == nil {
		return nil
	}
	return s.engine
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
// when nothing in it is eligible (see study.Scheduler.NextKey). Vocabulary pools
// honor word marks: known words leave the pool, weak words weigh more among the
// due ones.
func (s *Scheduler) NextKey(ctx context.Context, userID int64, kind study.ItemKind, direction string, allKeys []string, now time.Time) (string, error) {
	return s.core().NextKey(ctx, userID, kind, direction, allKeys, now)
}

// DueItem identifies one (kind, direction, item) triple picked for the mixed 今日の復習 queue.
type DueItem = study.DueItem

// NextDue returns the single most-overdue item across every drill and direction, the entry point for 今日の復習.
// An empty queue returns ok=false and a nil error. There is no random fallback.
func (s *Scheduler) NextDue(ctx context.Context, userID int64, now time.Time) (DueItem, bool, error) {
	return s.core().NextDue(ctx, userID, now)
}

// NextDueWhere returns the most-overdue row for which resolves reports true,
// skipping known words and the excluded rows. Exclusions apply only to this
// round and never change the learner's progress.
func (s *Scheduler) NextDueWhere(ctx context.Context, userID int64, now time.Time, resolves func(DueItem) (bool, error), excluded ...DueItem) (DueItem, bool, error) {
	return s.core().NextDueWhere(ctx, userID, now, resolves, excluded...)
}

// RecordAnswer updates FSRS progress for one answer (see study.Scheduler.RecordAnswer).
// A shadowing answer takes its self-rating from the attempt's Picked.
func (s *Scheduler) RecordAnswer(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, correct bool, mode study.InputMode, now time.Time, attempts ...study.AnswerAttempt) error {
	var attempt study.AnswerAttempt
	if len(attempts) > 0 {
		attempt = attempts[0]
	}
	return s.core().RecordAnswer(ctx, userID, kind, direction, itemKey, correct, mode, now, attempt)
}

// AnswersSince exposes the append-only answer history.
func (s *Scheduler) AnswersSince(ctx context.Context, userID int64, since time.Time) ([]study.AnswerRecord, error) {
	return s.core().AnswersSince(ctx, userID, since)
}

// DailyAnswers counts answers over the last days learner-local calendar days,
// oldest first, including days with no answers.
func (s *Scheduler) DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	return s.core().DailyAnswers(ctx, userID, now, days)
}

func (s *Scheduler) RecallReport(ctx context.Context, userID int64, now time.Time) (study.RecallReport, error) {
	if s == nil || s.repo == nil {
		return study.RecallReport{}, nil
	}
	return s.repo.RecallReport(ctx, userID, now)
}

// Stats summarizes overall progress for one item kind, for the stats view.
// A nil Scheduler returns zeros, so a missing database degrades to all-zero figures.
func (s *Scheduler) Stats(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (study.ProgressStats, error) {
	if s == nil || s.repo == nil {
		return study.ProgressStats{}, nil
	}
	return s.repo.Stats(ctx, userID, kind, now)
}

// LearnedKeys returns the ItemKeys whose every direction is in review for the kind, so a progress bar
// scopes its "have" count to the caller's current practice set rather than the kind's entire pool.
// A nil Scheduler returns nil and no error.
func (s *Scheduler) LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedKeys(ctx, userID, kind)
}

// LearnedKeysIn returns the ItemKeys of kind in review in one direction. A nil
// Scheduler returns nil and no error.
func (s *Scheduler) LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedKeysIn(ctx, userID, kind, direction)
}

// IntroducedKeys returns the ItemKeys of kind the learner has met: answered in any
// direction, or reserved as a new item by the daily plan. A nil Scheduler returns nil.
func (s *Scheduler) IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.IntroducedKeys(ctx, userID, kind)
}

// RetrievabilityFor returns each ItemKey's highest retrievability across every direction, for the
// browse list. A nil Scheduler returns nil and no error.
func (s *Scheduler) RetrievabilityFor(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]float64, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.RetrievabilityFor(ctx, userID, kind, now)
}

// ItemProgress returns every direction's progress row for one item, for the
// browse detail page. A nil Scheduler returns nil and no error.
func (s *Scheduler) ItemProgress(ctx context.Context, userID int64, kind study.ItemKind, itemKey string) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ItemProgress(ctx, userID, kind, itemKey)
}

// NeverAnswered reports whether the learner has no progress on the item in
// any direction. A failed read counts as answered, so the question is asked
// as usual.
func (s *Scheduler) NeverAnswered(ctx context.Context, userID int64, kind study.ItemKind, key string) bool {
	rows, err := s.ItemProgress(ctx, userID, kind, key)
	if err != nil {
		slog.WarnContext(ctx, "item progress read failed; asking without the word first", "kind", kind, "error", err)
		return false
	}
	return len(rows) == 0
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
func (s *Scheduler) ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []study.Progress) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: mark write without repository")
	}
	return s.repo.ApplyMarkWithResets(ctx, userID, itemKey, mark, resets)
}

// MostMissed returns up to limit items ordered by wrong-answer count descending,
// for the review view. A nil Scheduler returns nil and no error.
func (s *Scheduler) MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.MostMissed(ctx, userID, kind, limit)
}

// RestingCards returns the cards resting after too many missed days, the ones
// that come back first leading. A nil Scheduler returns nil and no error.
func (s *Scheduler) RestingCards(ctx context.Context, userID int64, now time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.RestingCards(ctx, userID, now)
}

// EndRest makes a resting card due now and reports whether it was resting.
func (s *Scheduler) EndRest(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, now time.Time) (bool, error) {
	if s == nil || s.repo == nil {
		return false, fmt.Errorf("scheduler: end rest without repository")
	}
	return s.repo.EndRest(ctx, userID, kind, direction, itemKey, now)
}

// DueCounts counts, by drill, the due cards the review queue would ask, given
// what asks says can be asked (see study.Scheduler.DueCounts). A nil Scheduler
// returns nil, so the home view omits figures instead of a misleading zero.
func (s *Scheduler) DueCounts(ctx context.Context, userID int64, now time.Time, asks func(DueItem) (bool, error)) (map[study.ItemKind]int, error) {
	return s.core().DueCounts(ctx, userID, now, asks)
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
func (s *Scheduler) TouchedSince(ctx context.Context, userID int64, since time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.TouchedSince(ctx, userID, since)
}

// Forecast counts the cards due on each of the next days learner-local calendar
// days, the first bucket today with overdue folded in, for the stats page's bar
// chart (see study.Scheduler.Forecast). A nil Scheduler returns nil, so a missing
// database degrades to no chart instead of a misleading flat zero.
func (s *Scheduler) Forecast(ctx context.Context, userID int64, now time.Time, days int, asks func(DueItem) (bool, error)) ([]study.ForecastDay, error) {
	return s.core().Forecast(ctx, userID, now, days, asks)
}

// ResetKind erases one drill's learning records. Like the mark writes it never
// nil-degrades: a reset that silently vanished would leave the learner believing
// the drill had restarted.
func (s *Scheduler) ResetKind(ctx context.Context, userID int64, kind study.ItemKind) error {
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

// KanaPicker returns a PickFunc asking the scheduler which kana to
// quiz next, for Quiz.Generate's optional picker argument. The pool's order is
// the teaching order new kana are introduced in (see NewQuiz).
func (s *Scheduler) KanaPicker(ctx context.Context, userID int64, direction domain.Direction, now time.Time, modes ...domain.Mode) PickFunc[domain.Kana] {
	mode := domain.ModeHiragana
	if len(modes) > 0 {
		mode = modes[0]
	}
	return poolPicker[domain.Kana](ctx, s, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), now)
}

// WordPicker returns a PickFunc asking the scheduler which word to quiz next,
// for WordQuiz.Generate's picker argument, scoped like KanaPicker's direction.
func (s *Scheduler) WordPicker(ctx context.Context, userID int64, direction domain.WordDirection, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemVocab, string(direction), now)
}

// VerbPicker returns a PickFunc asking the scheduler which verb to quiz next, for VerbQuiz.Generate.
// Its cards are domain.ItemVerb, so verb progress keeps separate boxes from vocabulary.
func (s *Scheduler) VerbPicker(ctx context.Context, userID int64, form domain.VerbForm, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemVerb, string(form), now)
}

// AdjectivePicker returns a PickFunc asking the scheduler which adjective to quiz next, for
// AdjectiveQuiz.Generate. Each form is its own direction under domain.ItemAdjective.
func (s *Scheduler) AdjectivePicker(ctx context.Context, userID int64, form domain.AdjForm, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemAdjective, string(form), now)
}

// ParticlePicker returns a PickFunc asking the scheduler which sentence to quiz next, for ParticleQuiz.Generate.
// The drill has a single direction, so there is no direction axis here.
func (s *Scheduler) ParticlePicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.ParticleSentence] {
	return poolPicker[domain.ParticleSentence](ctx, s, userID, domain.ItemParticle, domain.ParticleFill, now)
}

// ClozePicker returns a PickFunc asking the scheduler which sentence to quiz next, for ClozeQuiz.Generate.
// The drill has a single direction, like the particle drill.
func (s *Scheduler) ClozePicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.ClozeSentence] {
	return poolPicker[domain.ClozeSentence](ctx, s, userID, domain.ItemCloze, domain.ClozeFill, now)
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
func (s *Scheduler) ShadowDue(ctx context.Context, userID int64, now time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("shadowing progress unavailable")
	}
	return s.repo.Due(ctx, userID, domain.ItemShadow, "repeat", now, study.DueScanLimit)
}

// LearnedAt maps each item of kind whose every direction is in review to the
// time it got there.
func (s *Scheduler) LearnedAt(ctx context.Context, userID int64, kind study.ItemKind) (map[string]time.Time, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedAt(ctx, userID, kind)
}

// ActivityDays lists the learner's active 'YYYY-MM-DD' days.
func (s *Scheduler) ActivityDays(ctx context.Context, userID int64) ([]string, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	days, err := s.repo.ActivityDays(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load activity days: %w", err)
	}
	return days, nil
}

// WeekStreak counts the learner's active days by week in now's location; see
// domain.WeeklyStreak.
func (s *Scheduler) WeekStreak(ctx context.Context, userID int64, now time.Time) (domain.WeekStreak, error) {
	days, err := s.ActivityDays(ctx, userID)
	if err != nil {
		return domain.WeekStreak{}, err
	}
	return domain.WeeklyStreak(days, now), nil
}
