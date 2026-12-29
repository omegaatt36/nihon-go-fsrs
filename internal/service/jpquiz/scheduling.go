package jpquiz

import (
	"context"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func Policy() study.Policy {
	p := practice.CoursePolicy()
	p.MarkedKinds = map[study.ItemKind]bool{domain.ItemVocab: true}
	p.KnownMark, p.WeakMark, p.NextMark = domain.MarkKnown, domain.MarkWeak, domain.MarkNext
	p.WeakWeight = domain.WeakWeightFactor
	p.OrderedKinds = map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemOnyomi: true}
	p.RolloutDirections[domain.ItemVocab] = map[string]bool{string(domain.WordListeningWord): true}
	p.SelfRatedKinds = map[study.ItemKind]bool{domain.ItemShadow: true}
	p.Rest.Never = map[study.ItemKind]bool{domain.ItemKana: true, domain.ItemShadow: true}
	return p
}

func KanaPicker(ctx context.Context, s *practice.Scheduler, userID int64, mode domain.Mode, direction domain.Direction, now time.Time) practice.PickFunc[domain.Kana] {
	return practice.PoolPicker[domain.Kana](ctx, s, userID, domain.ItemKana, domain.KanaProgressDirection(mode, direction), now)
}

func WordPicker(ctx context.Context, s *practice.Scheduler, userID int64, direction domain.WordDirection, now time.Time) practice.PickFunc[domain.Word] {
	return practice.PoolPicker[domain.Word](ctx, s, userID, domain.ItemVocab, string(direction), now)
}

func VerbPicker(ctx context.Context, s *practice.Scheduler, userID int64, form domain.VerbForm, now time.Time) practice.PickFunc[domain.Word] {
	return practice.PoolPicker[domain.Word](ctx, s, userID, domain.ItemVerb, string(form), now)
}

func AdjectivePicker(ctx context.Context, s *practice.Scheduler, userID int64, form domain.AdjForm, now time.Time) practice.PickFunc[domain.Word] {
	return practice.PoolPicker[domain.Word](ctx, s, userID, domain.ItemAdjective, string(form), now)
}

func ParticlePicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) practice.PickFunc[domain.ParticleSentence] {
	return practice.PoolPicker[domain.ParticleSentence](ctx, s, userID, domain.ItemParticle, domain.ParticleFill, now)
}

func ClozePicker(ctx context.Context, s *practice.Scheduler, userID int64, now time.Time) practice.PickFunc[domain.ClozeSentence] {
	return practice.PoolPicker[domain.ClozeSentence](ctx, s, userID, domain.ItemCloze, domain.ClozeFill, now)
}

func VocabFilter(ctx context.Context, s *practice.Scheduler, userID int64) domain.WordFilter {
	marks := s.MarksFor(ctx, userID)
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
