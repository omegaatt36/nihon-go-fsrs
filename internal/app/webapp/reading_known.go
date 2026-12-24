package webapp

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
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

// knownWordsView is how much of one article the learner can already read and
// which of its words they can still ask to learn next.
type knownWordsView struct {
	// Words counts the article's content words, names left out; Known counts
	// those the learner has mastered, and Pct their share.
	Words    int
	Known    int
	Pct      int
	Readable bool
	// New counts the article's different words not met yet. Next holds the
	// item keys of those already asked for, to be taught before other words.
	New  int
	Next []string
}

// articleWords is an article measured against a learner's words. newKeys are
// the item keys its view counts as New, in reading order, and unknown the
// different words not mastered, as the dictionary spells them.
type articleWords struct {
	knownWordsView
	newKeys []string
	unknown []string
}

// knownWords measures each article against the learner's mastered words; nil
// when their progress cannot be read.
func (h *Handler) knownWords(ctx context.Context, userID int64, articles []reading.Article) map[string]knownWordsView {
	p, ok := h.loadWordProgress(ctx, userID)
	if !ok {
		return nil
	}
	index := h.learnerIndex(ctx, userID)
	out := make(map[string]knownWordsView, len(articles))
	for _, a := range articles {
		v, err := h.articleKnownWords(a, index, p)
		if err != nil {
			slog.WarnContext(ctx, "failed to measure an article's known words", "article", a.ID, "error", err)
			return nil
		}
		if v.Words > 0 {
			out[a.ID] = v.knownWordsView
		}
	}
	return out
}

// articleKnownWords counts every occurrence, so a word the passage repeats
// weighs as much as it does while reading. A word that neither the word list
// nor the learner's textbooks have counts as not known.
func (h *Handler) articleKnownWords(a reading.Article, index learnerIndex, p progress.Words) (articleWords, error) {
	var b strings.Builder
	for _, sentence := range a.Sentences {
		b.WriteString(domain.PlainSegments(sentence))
		b.WriteString("\n")
	}
	lemmas, err := h.reading.Lemmas(b.String())
	if err != nil {
		return articleWords{}, err
	}
	var v articleWords
	seen := map[string]bool{}
	for _, lemma := range lemmas {
		if lemma.Proper || slices.Contains(a.Names, lemma.Surface) {
			continue
		}
		v.Words++
		matches := index.matches(lemma)
		if len(matches) == 0 {
			// Which homophone the text means is a guess, good enough to count
			// one the learner knows but not to queue one.
			if slices.ContainsFunc(index.homophones(lemma), func(w domain.Word) bool { return p.IsLearned(w.ItemKey()) }) {
				v.Known++
			} else {
				v.addUnknown(lemma)
			}
			continue
		}
		word, state := pickMatch(matches, p)
		key := word.ItemKey()
		if p.IsLearned(key) {
			v.Known++
		} else {
			v.addUnknown(lemma)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		switch state {
		case readingWordNew:
			v.newKeys = append(v.newKeys, key)
		case readingWordNext:
			v.Next = append(v.Next, key)
		}
	}
	v.New = len(v.newKeys)
	if v.Words > 0 {
		v.Pct = v.Known * 100 / v.Words
	}
	v.Readable = v.Words >= minReadableWords && v.Pct >= readablePct
	return v, nil
}

func (v *articleWords) addUnknown(lemma reading.Lemma) {
	if !slices.Contains(v.unknown, lemma.Base) {
		v.unknown = append(v.unknown, lemma.Base)
	}
}

// pickMatch chooses the entry that stands for a word of the text when several
// share its spelling (私: わたし, わたくし): the one the learner is furthest
// with, else the easiest.
func pickMatch(matches []domain.Word, p progress.Words) (domain.Word, readingWordState) {
	rank := func(w domain.Word) int {
		key := w.ItemKey()
		switch {
		case p.IsLearned(key):
			return 0
		case p.Met(key):
			return 1
		case p.Marks[key] == domain.MarkNext:
			return 2
		}
		return 3
	}
	word := slices.MinFunc(matches, func(a, b domain.Word) int {
		// N5 is the easiest level, so a later name comes first.
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Level, a.Level))
	})
	return word, wordState(p, word.ItemKey())
}

// readablePassageView is a built-in passage the learner can read now.
type readablePassageView struct {
	ID    string
	Title string
	Pct   int
}

// readablePassages lists the built-in N5 passages readable now, easiest first.
// The app leaves out the ones marked as read, which only the device knows.
func (h *Handler) readablePassages(ctx context.Context, userID int64, p progress.Words) []readablePassageView {
	// Splitting the passages into words loads the dictionary, so a learner who
	// cannot know enough words yet is spared it.
	learned := len(p.Learned)
	for _, mark := range p.Marks {
		if mark == domain.MarkKnown {
			learned++
		}
	}
	if learned == 0 || !h.readingHas("n5") {
		return nil
	}
	feed, err := h.reading.Load(ctx, "n5")
	if err != nil {
		slog.WarnContext(ctx, "failed to load the N5 passages for home", "error", err)
		return nil
	}
	index := h.learnerIndex(ctx, userID)
	var out []readablePassageView
	for _, a := range feed.Articles {
		v, err := h.articleKnownWords(a, index, p)
		if err != nil {
			slog.WarnContext(ctx, "failed to measure a passage's known words", "article", a.ID, "error", err)
			return nil
		}
		if v.Readable {
			out = append(out, readablePassageView{ID: a.ID, Title: a.Title, Pct: v.Pct})
		}
	}
	return out
}

// handleReadingLearnNext puts every word of an article the learner has not met
// before their other new words, or takes all of them back.
func (h *Handler) handleReadingLearnNext(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	undo := r.PostFormValue("mark") == markUnmark
	if !undo && r.PostFormValue("mark") != domain.MarkNext {
		renderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	ctx := r.Context()
	article, ok := h.findArticle(w, r, userID, r.PostFormValue("source"), r.PostFormValue("id"))
	if !ok {
		return
	}
	index := h.learnerIndex(ctx, userID)
	measure := func() (articleWords, bool) {
		p, ok := h.loadWordProgress(ctx, userID)
		if !ok {
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return articleWords{}, false
		}
		v, err := h.articleKnownWords(article, index, p)
		if err != nil {
			slog.ErrorContext(ctx, "failed to find an article's words", "article", article.ID, "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return articleWords{}, false
		}
		return v, true
	}
	words, ok := measure()
	if !ok {
		return
	}
	keys, apply := words.newKeys, func(key string) error { return h.scheduler.Mark(ctx, userID, key, domain.MarkNext) }
	if undo {
		keys, apply = words.Next, func(key string) error { return h.scheduler.Unmark(ctx, userID, key) }
	}
	for _, key := range keys {
		if err := apply(key); err != nil {
			slog.ErrorContext(ctx, "failed to mark an article's words", "article", article.ID, "item_key", key, "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
	}
	if words, ok = measure(); !ok {
		return
	}
	if err := h.render(w, r, "reading_vocabulary", words.knownWordsView); err != nil {
		slog.ErrorContext(ctx, "failed to render an article's words", "error", err)
	}
}
