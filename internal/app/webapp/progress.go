package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// progressView is the learned fraction of a practice set. Show=false omits the figure
// entirely; a configured database with no progress still renders a real 0.
type progressView struct {
	Show  bool
	Have  int
	Total int
}

func (h *Handler) kanaProgress(ctx context.Context, userID int64, set domain.KanaSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemKana, h.kanaPoolKeys[set]))
}

func (h *Handler) vocabProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemVocab, h.vocabPoolKeys[set]))
}

func (h *Handler) verbProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemVerb, h.verbPoolKeys[set]))
}

func (h *Handler) adjectiveProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemAdjective, h.adjectivePoolKeys[set]))
}

func (h *Handler) particleProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemParticle, h.particlePoolKeys[set]))
}

func (h *Handler) clozeProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemCloze, h.clozePoolKeys[set]))
}

// sentenceProgress counts the sentences learned from their translation, of every
// course up to the lesson it has reached. ok is false when the learner has fewer than four, too few to
// ask a question, so the home screen leaves the drill out.
func (h *Handler) sentenceProgress(ctx context.Context, userID int64) (progressView, bool) {
	if h.courses == nil {
		return progressView{}, false
	}
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course sentences for home", "error", err)
		return progressView{}, false
	}
	reached := sentences.reached()
	if len(reached) < 4 {
		return progressView{}, false
	}
	if h.scheduler == nil {
		return progressView{}, true
	}
	learned, err := h.scheduler.LearnedKeysIn(ctx, userID, domain.ItemSentence, domain.SentenceCompose)
	if err != nil {
		slog.WarnContext(ctx, "failed to load learned course sentences for home", "error", err)
		return progressView{}, true
	}
	have := 0
	for _, s := range reached {
		if _, ok := learned[s.ItemKey()]; ok {
			have++
		}
	}
	return progressView{Show: true, Have: have, Total: len(reached)}, true
}

// orderProgress counts the learned word-order sentences of every course up to
// the lesson it has reached. ok is false when no course has one reached, so
// the home screen leaves the drill out.
func (h *Handler) orderProgress(ctx context.Context, userID int64) (progressView, bool) {
	if h.courses == nil {
		return progressView{}, false
	}
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course word-order sentences for home", "error", err)
		return progressView{}, false
	}
	reached := sentences.ordersReached()
	if len(reached) == 0 {
		return progressView{}, false
	}
	if h.scheduler == nil {
		return progressView{}, true
	}
	keys := make([]string, len(reached))
	for i, o := range reached {
		keys[i] = o.ItemKey()
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemOrder, keys)), true
}

// grammarProgress counts the learned grammar points of every course up to the
// lesson it has reached, plus the textbook-free points. ok is false when there
// is no point to ask, so the home screen leaves the drill out.
func (h *Handler) grammarProgress(ctx context.Context, userID int64) (progressView, bool) {
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course grammar for home", "error", err)
		return progressView{}, false
	}
	reached := sentences.grammarReached()
	if len(reached) == 0 {
		return progressView{}, false
	}
	if h.scheduler == nil {
		return progressView{}, true
	}
	keys := make([]string, len(reached))
	for i, g := range reached {
		keys[i] = g.ItemKey()
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemGrammar, keys)), true
}

// counterProgress covers every numbers-and-counters item; the table is static, so it needs no pool map.
func (h *Handler) counterProgress(ctx context.Context, userID int64) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemCounter, practice.CounterPoolKeys(domain.CounterAllGroups)))
}

// kanjiProgress covers the kanji of set.
func (h *Handler) kanjiProgress(ctx context.Context, userID int64, set domain.WordSet) progressView {
	if h.scheduler == nil {
		return progressView{}
	}
	return progressFromKeys(learnedProgress(ctx, h.scheduler, userID, domain.ItemKanji, h.kanjiPoolKeys[set]))
}

// learnedProgress counts poolKeys entries present in the scheduler's learned keys.
// ok is false on an empty pool or repository error, so callers hide the bar.
func learnedProgress(ctx context.Context, scheduler *practice.Scheduler, userID int64, kind study.ItemKind, poolKeys []string) (have, total int, ok bool) {
	if len(poolKeys) == 0 {
		return 0, 0, false
	}
	learned, err := scheduler.LearnedKeys(ctx, userID, kind)
	if err != nil {
		return 0, 0, false
	}
	for _, k := range poolKeys {
		if _, ok := learned[k]; ok {
			have++
		}
	}
	return have, len(poolKeys), true
}

func progressFromKeys(have, total int, ok bool) progressView {
	if !ok {
		return progressView{}
	}
	return progressView{Show: true, Have: have, Total: total}
}

// dueCountView mirrors progressView's Show rule. Show is false only when no progress
// database is configured, because a rendered 0 would read as "nothing due".
type dueCountView struct {
	Show  bool
	Count int
}
