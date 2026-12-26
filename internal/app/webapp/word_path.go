package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// wordPathLevels is the order a beginner works through the JLPT vocabulary.
var wordPathLevels = []domain.WordSet{domain.SetN5, domain.SetN4, domain.SetN3, domain.SetN2, domain.SetN1}

// wordPathView is the home screen's vocabulary path: the easiest JLPT level whose
// words are not all learned, split into learned, being learned and not yet met.
// A word the learner marked 已會 counts as learned: the drills skip it, so it
// would otherwise stay unmet forever.
type wordPathView struct {
	Show     bool
	Set      string
	Label    string
	Total    int
	Learned  int
	Learning int
	Unseen   int
	// DaysLeft estimates the days until every word of the level has been met at
	// the daily plan's new-item limit. Zero when nothing is left or the limit is 0.
	DaysLeft int
	// Done is true once every level's words are learned.
	Done bool
}

// loadWordProgress reads the learner's progress in the drill that asks their
// course words, which is also the word list's drill; ok is false when
// there is no database or it failed, and the progress figures are then omitted.
func (h *Handler) loadWordProgress(ctx context.Context, userID int64) (progress.Words, bool) {
	if h.scheduler == nil {
		return progress.Words{}, false
	}
	words, err := progress.LoadWords(ctx, h.scheduler, userID, h.words.Kind)
	if err != nil {
		slog.WarnContext(ctx, "failed to load word progress", "error", err)
		return progress.Words{}, false
	}
	return words, true
}

// levelView is one JLPT level's word counts, with the days left at newLimit.
func (h *Handler) levelView(p progress.Words, set domain.WordSet, newLimit int) wordPathView {
	keys := h.wordLevels[set]
	v := wordPathView{Show: true, Set: string(set), Label: set.Label(), Total: len(keys)}
	v.Learned, v.Learning, v.Unseen = p.Count(keys)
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
	for _, set := range wordPathLevels {
		if len(h.wordLevels[set]) == 0 {
			continue
		}
		anyLevel = true
		if v := h.levelView(p, set, newLimit); v.Learned < v.Total {
			return v
		}
	}
	if !anyLevel {
		return wordPathView{}
	}
	return wordPathView{Show: true, Done: true}
}
