package japanese

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

const (
	readablePct      = 90
	minReadableWords = 10
	longTextWords    = 150
	frequentWords    = 12
	frequentAtLeast  = 2
)

type articleWords struct {
	passage.KnownWords
	offered []*offeredWord
	unknown []string
}

type offeredWord struct {
	word    domain.Word
	surface string
	state   passage.WordState
	count   int
}

func newKeys(words []*offeredWord) []string {
	var keys []string
	for _, w := range words {
		if w.state == passage.WordNew {
			keys = append(keys, w.word.ItemKey())
		}
	}
	return keys
}

func (v articleWords) frequent() []*offeredWord {
	if v.Words < longTextWords {
		return nil
	}
	words := slices.DeleteFunc(slices.Clone(v.offered), func(w *offeredWord) bool { return w.count < frequentAtLeast })
	slices.SortStableFunc(words, func(a, b *offeredWord) int {
		return cmp.Or(cmp.Compare(b.count, a.count), cmp.Compare(b.word.Level, a.word.Level))
	})
	return words[:min(len(words), frequentWords)]
}

func frequentWordViews(words []*offeredWord, english bool) []passage.Word {
	views := make([]passage.Word, 0, len(words))
	for _, w := range words {
		view := newReadingWordView(w.word, w.surface, w.state, english)
		view.Count = w.count
		views = append(views, view)
	}
	return views
}

func (rd readingPages) knownWords(ctx context.Context, userID int64, articles []reading.Article) map[string]articleWords {
	p, ok := rd.WordProgress(ctx, userID)
	if !ok {
		return nil
	}
	index := rd.learnerIndex(ctx, userID)
	out := make(map[string]articleWords, len(articles))
	for _, a := range articles {
		v, err := rd.articleKnownWords(a, index, p)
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

func (rd readingPages) knownPct(ctx context.Context, userID int64, a reading.Article) *int {
	known, ok := rd.knownWords(ctx, userID, []reading.Article{a})[a.ID]
	if !ok {
		return nil
	}
	return &known.Pct
}

func (rd readingPages) articleKnownWords(a reading.Article, index learnerIndex, p progress.Words) (articleWords, error) {
	var b strings.Builder
	for _, sentence := range a.Sentences {
		b.WriteString(domain.PlainSegments(sentence))
		b.WriteString("\n")
	}
	lemmas, err := rd.reader.Lemmas(b.String())
	if err != nil {
		return articleWords{}, err
	}
	var v articleWords
	unknown := map[string]bool{}
	addUnknown := func(lemma reading.Lemma) {
		if !unknown[lemma.Base] {
			unknown[lemma.Base] = true
			v.unknown = append(v.unknown, lemma.Base)
		}
	}
	seen := map[string]*offeredWord{}
	for _, lemma := range lemmas {
		if lemma.Proper || slices.Contains(a.Names, lemma.Surface) {
			continue
		}
		v.Words++
		matches := index.matches(lemma)
		if len(matches) == 0 {
			if slices.ContainsFunc(index.homophones(lemma), func(w domain.Word) bool { return p.IsLearned(w.ItemKey()) }) {
				v.Known++
			} else {
				addUnknown(lemma)
			}
			continue
		}
		word, state := pickMatch(matches, p)
		key := word.ItemKey()
		if p.IsLearned(key) {
			v.Known++
		} else {
			addUnknown(lemma)
		}
		offered, again := seen[key]
		if !again && state != passage.WordMet {
			offered = &offeredWord{word: word, surface: lemma.Surface, state: state}
			v.offered = append(v.offered, offered)
			if state == passage.WordNext {
				v.Next = append(v.Next, key)
			}
		}
		seen[key] = offered
		if offered != nil {
			offered.count++
		}
	}
	v.New = len(newKeys(v.offered))
	if v.Words > 0 {
		v.Pct = v.Known * 100 / v.Words
	}
	v.Readable = v.Words >= minReadableWords && v.Pct >= readablePct
	return v, nil
}

func pickMatch(matches []domain.Word, p progress.Words) (domain.Word, passage.WordState) {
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
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(b.Level, a.Level))
	})
	return word, wordState(p, word.ItemKey())
}

func (rd readingPages) readable(ctx context.Context, userID int64, p progress.Words) []webpart.ReadablePassage {
	learned := len(p.Learned)
	for _, mark := range p.Marks {
		if mark == domain.MarkKnown {
			learned++
		}
	}
	if learned == 0 {
		return nil
	}
	feed, err := rd.reader.Load(ctx, "n5")
	if err != nil {
		slog.WarnContext(ctx, "failed to load the N5 passages for home", "error", err)
		return nil
	}
	index := rd.learnerIndex(ctx, userID)
	var out []webpart.ReadablePassage
	for _, a := range feed.Articles {
		v, err := rd.articleKnownWords(a, index, p)
		if err != nil {
			slog.WarnContext(ctx, "failed to measure a passage's known words", "article", a.ID, "error", err)
			return nil
		}
		if v.Readable {
			out = append(out, webpart.ReadablePassage{ID: a.ID, Title: a.Title, Pct: v.Pct})
		}
	}
	return out
}

func (rd readingPages) learnNext(w http.ResponseWriter, r *http.Request, userID int64) {
	if err := r.ParseForm(); err != nil {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	undo := r.PostFormValue("mark") == markUnmark
	if !undo && r.PostFormValue("mark") != domain.MarkNext {
		webpart.RenderError(w, r, http.StatusBadRequest, "bad request")
		return
	}
	ctx := r.Context()
	article, ok := rd.findArticle(w, r, userID, r.PostFormValue("source"), r.PostFormValue("id"))
	if !ok {
		return
	}
	index := rd.learnerIndex(ctx, userID)
	measure := func() (articleWords, bool) {
		p, ok := rd.WordProgress(ctx, userID)
		if !ok {
			webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return articleWords{}, false
		}
		v, err := rd.articleKnownWords(article, index, p)
		if err != nil {
			slog.ErrorContext(ctx, "failed to find an article's words", "article", article.ID, "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return articleWords{}, false
		}
		return v, true
	}
	words, ok := measure()
	if !ok {
		return
	}
	offered := words.offered
	if r.PostFormValue("words") == "frequent" {
		offered = words.frequent()
	}
	keys, apply := newKeys(offered), func(key string) error { return rd.Scheduler().Mark(ctx, userID, key, domain.MarkNext) }
	if undo {
		keys, apply = words.Next, func(key string) error { return rd.Scheduler().Unmark(ctx, userID, key) }
	}
	for _, key := range keys {
		if err := apply(key); err != nil {
			slog.ErrorContext(ctx, "failed to mark an article's words", "article", article.ID, "item_key", key, "error", err)
			webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
	}
	if words, ok = measure(); !ok {
		return
	}
	if err := rd.Render(w, r, "reading_vocabulary", words.KnownWords); err != nil {
		slog.ErrorContext(ctx, "failed to render an article's words", "error", err)
	}
}
