package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// sentenceProgress counts the sentences learned from their translation, of every
// course up to the lesson it has reached. ok is false when the learner has fewer than four, too few to
// ask a question, so the home screen leaves the drill out.
func (h *Handler) sentenceProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if h.courses == nil {
		return webpart.Progress{}, false
	}
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course sentences for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := sentences.reached()
	if len(reached) < 4 {
		return webpart.Progress{}, false
	}
	if h.scheduler == nil {
		return webpart.Progress{}, true
	}
	learned, err := h.scheduler.LearnedKeysIn(ctx, userID, domain.ItemSentence, domain.SentenceCompose)
	if err != nil {
		slog.WarnContext(ctx, "failed to load learned course sentences for home", "error", err)
		return webpart.Progress{}, true
	}
	have := 0
	for _, s := range reached {
		if _, ok := learned[s.ItemKey()]; ok {
			have++
		}
	}
	return webpart.Progress{Show: true, Have: have, Total: len(reached)}, true
}

// orderProgress counts the learned word-order sentences of every course up to
// the lesson it has reached. ok is false when no course has one reached, so
// the home screen leaves the drill out.
func (h *Handler) orderProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	if h.courses == nil {
		return webpart.Progress{}, false
	}
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course word-order sentences for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := sentences.ordersReached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	if h.scheduler == nil {
		return webpart.Progress{}, true
	}
	keys := make([]string, len(reached))
	for i, o := range reached {
		keys[i] = o.ItemKey()
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, domain.ItemOrder, keys), true
}

// grammarProgress counts the learned grammar points of every course up to the
// lesson it has reached, plus the textbook-free points. ok is false when there
// is no point to ask, so the home screen leaves the drill out.
func (h *Handler) grammarProgress(ctx context.Context, userID int64) (webpart.Progress, bool) {
	sentences, err := h.loadLearnerSentences(ctx, userID)
	if err != nil {
		slog.WarnContext(ctx, "failed to load course grammar for home", "error", err)
		return webpart.Progress{}, false
	}
	reached := sentences.grammarReached()
	if len(reached) == 0 {
		return webpart.Progress{}, false
	}
	if h.scheduler == nil {
		return webpart.Progress{}, true
	}
	keys := make([]string, len(reached))
	for i, g := range reached {
		keys[i] = g.ItemKey()
	}
	return webpart.PoolProgress(ctx, h.scheduler, userID, domain.ItemGrammar, keys), true
}

// dueCountView mirrors webpart.Progress's Show rule. Show is false only when no progress
// database is configured, because a rendered 0 would read as "nothing due".
type dueCountView struct {
	Show  bool
	Count int
}
