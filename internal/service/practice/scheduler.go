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

const (
	PlanSentences = 2
	PlanGrammar   = 1
)

var japanesePolicy = study.Policy{
	MarkedKinds:  map[study.ItemKind]bool{domain.ItemVocab: true},
	KnownMark:    domain.MarkKnown,
	WeakMark:     domain.MarkWeak,
	WeakWeight:   domain.WeakWeightFactor,
	NextMark:     domain.MarkNext,
	OrderedKinds: map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemOnyomi: true},
	RolloutDirections: map[study.ItemKind]map[string]bool{
		domain.ItemVocab:      {string(domain.WordListeningWord): true},
		domain.ItemSentence:   {domain.SentenceListening: true},
		domain.ItemLessonWord: {domain.LessonWordListening: true},
	},
	RolloutDailyStarts: 10,
	ExtraDailyStarts:   map[study.ItemKind]int{domain.ItemSentence: PlanSentences, domain.ItemGrammar: PlanGrammar},
	SelfRatedKinds:     map[study.ItemKind]bool{domain.ItemShadow: true},
	Rest: study.RestRule{
		MissedDays: 5,
		Window:     30 * 24 * time.Hour,
		For:        14 * 24 * time.Hour,
		Never:      map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemShadow: true},
	},
}

type Scheduler struct {
	repo    ProgressRepository
	engine  *study.Scheduler
	buckets []study.Bucket
}

func NewScheduler(repo ProgressRepository) *Scheduler {
	return &Scheduler{repo: repo, engine: study.NewScheduler(repo, japanesePolicy)}
}

func newSchedulerWithRand(repo ProgressRepository, rng *rand.Rand) *Scheduler {
	return &Scheduler{repo: repo, engine: study.NewScheduler(repo, japanesePolicy, study.WithRand(rng))}
}

func (s *Scheduler) core() *study.Scheduler {
	if s == nil {
		return nil
	}
	return s.engine
}

func (s *Scheduler) marks(ctx context.Context, userID int64) map[string]string {
	marks, err := s.repo.MarksFor(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load word marks; picking without them", "error", err)
		return nil
	}
	return marks
}

func (s *Scheduler) NextKey(ctx context.Context, userID int64, kind study.ItemKind, direction string, allKeys []string, now time.Time) (string, error) {
	if s != nil && len(s.buckets) > 0 {
		return s.core().NextKeyFrom(ctx, userID, kind, direction, allKeys, now, s.buckets...)
	}
	return s.core().NextKey(ctx, userID, kind, direction, allKeys, now)
}

func (s *Scheduler) From(buckets ...study.Bucket) *Scheduler {
	if s == nil {
		return nil
	}
	only := *s
	only.buckets = buckets
	return &only
}

func (s *Scheduler) PlannedLeft(ctx context.Context, userID int64, kind study.ItemKind, direction string, keys []string, now time.Time) (int, error) {
	return s.core().PlannedLeft(ctx, userID, kind, direction, keys, now)
}

type DueItem = study.DueItem

func (s *Scheduler) NextDue(ctx context.Context, userID int64, now time.Time) (DueItem, bool, error) {
	return s.core().NextDue(ctx, userID, now)
}

func (s *Scheduler) NextDueWhere(ctx context.Context, userID int64, now time.Time, resolves func(DueItem) (bool, error), excluded ...DueItem) (DueItem, bool, error) {
	return s.core().NextDueWhere(ctx, userID, now, resolves, excluded...)
}

func (s *Scheduler) RecordAnswer(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, correct bool, mode study.InputMode, now time.Time, attempts ...study.AnswerAttempt) error {
	var attempt study.AnswerAttempt
	if len(attempts) > 0 {
		attempt = attempts[0]
	}
	return s.core().RecordAnswer(ctx, userID, kind, direction, itemKey, correct, mode, now, attempt)
}

func (s *Scheduler) AnswersSince(ctx context.Context, userID int64, since time.Time) ([]study.AnswerRecord, error) {
	return s.core().AnswersSince(ctx, userID, since)
}

func (s *Scheduler) DailyAnswers(ctx context.Context, userID int64, now time.Time, days int) ([]study.DailyAnswerCount, error) {
	return s.core().DailyAnswers(ctx, userID, now, days)
}

func (s *Scheduler) RecallReport(ctx context.Context, userID int64, now time.Time) (study.RecallReport, error) {
	if s == nil || s.repo == nil {
		return study.RecallReport{}, nil
	}
	return s.repo.RecallReport(ctx, userID, now)
}

func (s *Scheduler) Stats(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (study.ProgressStats, error) {
	if s == nil || s.repo == nil {
		return study.ProgressStats{}, nil
	}
	return s.repo.Stats(ctx, userID, kind, now)
}

func (s *Scheduler) LearnedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedKeys(ctx, userID, kind)
}

func (s *Scheduler) LearnedKeysIn(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedKeysIn(ctx, userID, kind, direction)
}

func (s *Scheduler) IntroducedKeys(ctx context.Context, userID int64, kind study.ItemKind) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.IntroducedKeys(ctx, userID, kind)
}

func (s *Scheduler) IntroducedToday(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]struct{}, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.IntroducedToday(ctx, userID, kind, now)
}

func (s *Scheduler) RetrievabilityFor(ctx context.Context, userID int64, kind study.ItemKind, now time.Time) (map[string]float64, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.RetrievabilityFor(ctx, userID, kind, now)
}

func (s *Scheduler) ItemProgress(ctx context.Context, userID int64, kind study.ItemKind, itemKey string) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.ItemProgress(ctx, userID, kind, itemKey)
}

func (s *Scheduler) NeverAnswered(ctx context.Context, userID int64, kind study.ItemKind, key string) bool {
	rows, err := s.ItemProgress(ctx, userID, kind, key)
	if err != nil {
		slog.WarnContext(ctx, "item progress read failed; asking without the word first", "kind", kind, "error", err)
		return false
	}
	return len(rows) == 0
}

func (s *Scheduler) MarksFor(ctx context.Context, userID int64) map[string]string {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.marks(ctx, userID)
}

// why: mark writes never nil-degrade like reads do; a silently vanished write would report success the learner cannot verify, so it surfaces as a 500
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

func (s *Scheduler) ApplyMarkWithResets(ctx context.Context, userID int64, itemKey, mark string, resets []study.Progress) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: mark write without repository")
	}
	return s.repo.ApplyMarkWithResets(ctx, userID, itemKey, mark, resets)
}

func (s *Scheduler) MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.MostMissed(ctx, userID, kind, limit)
}

func (s *Scheduler) RestingCards(ctx context.Context, userID int64, now time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.RestingCards(ctx, userID, now)
}

func (s *Scheduler) EndRest(ctx context.Context, userID int64, kind study.ItemKind, direction, itemKey string, now time.Time) (bool, error) {
	if s == nil || s.repo == nil {
		return false, fmt.Errorf("scheduler: end rest without repository")
	}
	return s.repo.EndRest(ctx, userID, kind, direction, itemKey, now)
}

func (s *Scheduler) DueCounts(ctx context.Context, userID int64, now time.Time, asks func(DueItem) (bool, error)) (map[study.ItemKind]int, error) {
	return s.core().DueCounts(ctx, userID, now, asks)
}

func (s *Scheduler) Streak(ctx context.Context, userID int64, now time.Time) (int, error) {
	if s == nil || s.repo == nil {
		return 0, nil
	}
	return s.repo.Streak(ctx, userID, now)
}

func (s *Scheduler) TouchedSince(ctx context.Context, userID int64, since time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.TouchedSince(ctx, userID, since)
}

func (s *Scheduler) Forecast(ctx context.Context, userID int64, now time.Time, days int, asks func(DueItem) (bool, error)) ([]study.ForecastDay, error) {
	return s.core().Forecast(ctx, userID, now, days, asks)
}

func (s *Scheduler) ResetKind(ctx context.Context, userID int64, kind study.ItemKind) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("scheduler: reset without repository")
	}
	return s.repo.ResetKind(ctx, userID, kind)
}

func (s *Scheduler) PurgeGuestProgress(ctx context.Context, before time.Time) error {
	if s == nil || s.repo == nil {
		return nil
	}
	return s.repo.DeleteGuestProgressBefore(ctx, before)
}

func (s *Scheduler) KanaPicker(ctx context.Context, userID int64, direction domain.Direction, now time.Time, modes ...domain.Mode) PickFunc[domain.Kana] {
	mode := domain.ModeHiragana
	if len(modes) > 0 {
		mode = modes[0]
	}
	return poolPicker[domain.Kana](ctx, s, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), now)
}

func (s *Scheduler) WordPicker(ctx context.Context, userID int64, direction domain.WordDirection, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemVocab, string(direction), now)
}

func (s *Scheduler) VerbPicker(ctx context.Context, userID int64, form domain.VerbForm, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemVerb, string(form), now)
}

func (s *Scheduler) AdjectivePicker(ctx context.Context, userID int64, form domain.AdjForm, now time.Time) PickFunc[domain.Word] {
	return poolPicker[domain.Word](ctx, s, userID, domain.ItemAdjective, string(form), now)
}

func (s *Scheduler) ParticlePicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.ParticleSentence] {
	return poolPicker[domain.ParticleSentence](ctx, s, userID, domain.ItemParticle, domain.ParticleFill, now)
}

func (s *Scheduler) ClozePicker(ctx context.Context, userID int64, now time.Time) PickFunc[domain.ClozeSentence] {
	return poolPicker[domain.ClozeSentence](ctx, s, userID, domain.ItemCloze, domain.ClozeFill, now)
}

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

func (s *Scheduler) ShadowDue(ctx context.Context, userID int64, now time.Time) ([]study.Progress, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("shadowing progress unavailable")
	}
	return s.repo.Due(ctx, userID, domain.ItemShadow, "repeat", now, study.DueScanLimit)
}

func (s *Scheduler) LearnedAt(ctx context.Context, userID int64, kind study.ItemKind) (map[string]time.Time, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.LearnedAt(ctx, userID, kind)
}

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

func (s *Scheduler) WeekStreak(ctx context.Context, userID int64, now time.Time) (domain.WeekStreak, error) {
	days, err := s.ActivityDays(ctx, userID)
	if err != nil {
		return domain.WeekStreak{}, err
	}
	return domain.WeeklyStreak(days, now), nil
}
