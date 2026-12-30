package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

type wordPathView struct {
	Show     bool
	Set      string
	Label    string
	Total    int
	Learned  int
	Learning int
	Unseen   int
	DaysLeft int
	Done     bool
}

func (h *Handler) loadWordProgress(ctx context.Context, userID int64) (progress.Words, bool) {
	if h.scheduler == nil {
		return progress.Words{}, false
	}
	words, err := progress.LoadWords(ctx, reportSchedule{h.scheduler, h}, userID, h.words.Kind)
	if err != nil {
		slog.WarnContext(ctx, "failed to load word progress", "error", err)
		return progress.Words{}, false
	}
	return words, true
}

func levelView(p progress.Words, level webpart.WordLevel, newLimit int) wordPathView {
	v := wordPathView{Show: true, Set: level.ID, Label: level.Label, Total: len(level.Keys)}
	v.Learned, v.Learning, v.Unseen = p.Count(level.Keys)
	if v.Unseen > 0 && newLimit > 0 {
		v.DaysLeft = (v.Unseen + newLimit - 1) / newLimit
	}
	return v
}

func (h *Handler) wordPath(p progress.Words, ok bool, newLimit int) wordPathView {
	if !ok {
		return wordPathView{}
	}
	anyLevel := false
	for _, level := range h.wordLevels {
		if len(level.Keys) == 0 {
			continue
		}
		anyLevel = true
		if v := levelView(p, level, newLimit); v.Learned < v.Total {
			return v
		}
	}
	if !anyLevel {
		return wordPathView{}
	}
	return wordPathView{Show: true, Done: true}
}
