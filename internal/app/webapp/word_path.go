package webapp

import (
	"context"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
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

// wordProgress is what the learner has learned and met among the vocabulary,
// loaded once per home request and shared by the word path and the tracks.
type wordProgress struct {
	learned    map[string]struct{}
	introduced map[string]struct{}
	marks      map[string]string
}

// loadWordProgress reads the learner's vocabulary progress; ok is false when
// there is no database or it failed, and the progress figures are then omitted.
func (h *Handler) loadWordProgress(ctx context.Context, userID int64) (wordProgress, bool) {
	if h.scheduler == nil || h.wordQuiz == nil {
		return wordProgress{}, false
	}
	learned, err := h.scheduler.LearnedKeys(ctx, userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(ctx, "failed to load learned words", "error", err)
		return wordProgress{}, false
	}
	introduced, err := h.scheduler.IntroducedKeys(ctx, userID, domain.ItemVocab)
	if err != nil {
		slog.WarnContext(ctx, "failed to load met words", "error", err)
		return wordProgress{}, false
	}
	return wordProgress{learned: learned, introduced: introduced, marks: h.scheduler.MarksFor(ctx, userID)}, true
}

// isLearned counts a word marked 已會 as learned.
func (p wordProgress) isLearned(key string) bool {
	_, ok := p.learned[key]
	return ok || p.marks[key] == domain.MarkKnown
}

func (p wordProgress) isLearning(key string) bool {
	_, ok := p.introduced[key]
	return ok && !p.isLearned(key)
}

// met reports whether the learner has started a word or marked it known.
func (p wordProgress) met(key string) bool {
	_, ok := p.introduced[key]
	return ok || p.isLearned(key)
}

// count splits keys into learned, being learned and not yet met.
func (p wordProgress) count(keys []string) (learned, learning, unseen int) {
	for _, key := range keys {
		switch {
		case p.isLearned(key):
			learned++
		case p.isLearning(key):
			learning++
		default:
			unseen++
		}
	}
	return learned, learning, unseen
}

// levelView is one JLPT level's word counts, with the days left at newLimit.
func (h *Handler) levelView(p wordProgress, set domain.WordSet, newLimit int) wordPathView {
	keys := h.vocabPoolKeys[set]
	v := wordPathView{Show: true, Set: string(set), Label: set.Label(), Total: len(keys)}
	v.Learned, v.Learning, v.Unseen = p.count(keys)
	if v.Unseen > 0 && newLimit > 0 {
		v.DaysLeft = (v.Unseen + newLimit - 1) / newLimit
	}
	return v
}

func (h *Handler) wordPath(p wordProgress, ok bool, newLimit int) wordPathView {
	if !ok {
		return wordPathView{}
	}
	anyLevel := false
	for _, set := range wordPathLevels {
		if len(h.vocabPoolKeys[set]) == 0 {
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
