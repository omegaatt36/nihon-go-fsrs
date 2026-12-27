package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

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

type dueCountView struct {
	Show  bool
	Count int
}
