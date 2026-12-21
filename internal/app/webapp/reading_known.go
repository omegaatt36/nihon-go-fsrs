package webapp

import (
	"context"
	"log/slog"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const (
	// readablePct is the share of an article's words a learner must have
	// mastered for the reading list to call it readable now.
	readablePct = 90
	// minReadableWords keeps a passage too short to judge from being called readable.
	minReadableWords = 10
)

// knownWordsView is how much of one article the learner can already read.
type knownWordsView struct {
	// Words counts the article's content words, names left out; Known counts
	// those the learner has mastered, and Pct their share.
	Words    int
	Known    int
	Pct      int
	Readable bool
}

// knownWords measures each article against the learner's mastered words; nil
// when their progress cannot be read.
func (h *Handler) knownWords(ctx context.Context, userID int64, articles []reading.Article) map[string]knownWordsView {
	p, ok := h.loadWordProgress(ctx, userID)
	if !ok || h.readingIdx == nil {
		return nil
	}
	out := make(map[string]knownWordsView, len(articles))
	for _, a := range articles {
		v, err := h.articleKnownWords(a, p)
		if err != nil {
			slog.WarnContext(ctx, "failed to measure an article's known words", "article", a.ID, "error", err)
			return nil
		}
		if v.Words > 0 {
			out[a.ID] = v
		}
	}
	return out
}

// articleKnownWords counts every occurrence, so a word the passage repeats
// weighs as much as it does while reading. A word not in the word list counts
// as not known.
func (h *Handler) articleKnownWords(a reading.Article, p progress.Words) (knownWordsView, error) {
	var b strings.Builder
	for _, sentence := range a.Sentences {
		b.WriteString(domain.PlainSegments(sentence))
		b.WriteString("\n")
	}
	lemmas, err := h.reading.Lemmas(b.String())
	if err != nil {
		return knownWordsView{}, err
	}
	var v knownWordsView
	for _, lemma := range lemmas {
		if lemma.Proper {
			continue
		}
		v.Words++
		for _, word := range h.catalogMatches(lemma) {
			if p.IsLearned(word.ItemKey()) {
				v.Known++
				break
			}
		}
	}
	if v.Words > 0 {
		v.Pct = v.Known * 100 / v.Words
	}
	v.Readable = v.Words >= minReadableWords && v.Pct >= readablePct
	return v, nil
}
