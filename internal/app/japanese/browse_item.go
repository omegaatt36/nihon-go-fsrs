package japanese

import (
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type RubySegView struct {
	Text    string
	Reading string
}

type ProgressRowView struct {
	DirectionKey string
	Direction    string
	Percent      int
	Correct      int
	Wrong        int
	Due          string
}

type BrowseItemView struct {
	Word            domain.Word
	Level           string
	Mark            string
	HasAudio        bool
	KanjiRuby       []RubySegView
	ExampleRuby     []domain.RubySegment
	ExampleEN       string
	Practiced       bool
	Rows            []ProgressRowView
	MnemonicAllowed bool
	Mnemonic        *webpart.MnemonicView
}

var browseItemDirectionOrder = []domain.WordDirection{
	domain.WordKanjiReading,
	domain.WordReadingMeaning,
	domain.WordMeaningReading,
	domain.WordListening,
	domain.WordListeningWord,
}

func (p wordPages) loadItem(r *http.Request, userID int64, key string) (BrowseItemView, bool) {
	ctx := r.Context()
	word, found := p.FindWord(ctx, userID, key)
	if !found {
		return BrowseItemView{}, false
	}

	view := BrowseItemView{
		Word:      word,
		Level:     string(word.Level),
		HasAudio:  word.HasAudio(),
		ExampleEN: word.ExampleEN,
	}
	if affixes, ok := domain.SplitAffixes(word.Kanji, word.Kana); ok {
		view.KanjiRuby = []RubySegView{
			{Text: affixes.Prefix},
			{Text: affixes.Stem, Reading: affixes.Reading},
			{Text: affixes.Suffix},
		}
	}
	if word.ExampleJP != "" {
		view.ExampleRuby = domain.ParseRuby(word.ExampleJP)
	}

	rows, err := p.Scheduler().ItemProgress(ctx, userID, domain.ItemVocab, key)
	if err != nil {
		slog.WarnContext(ctx, "failed to load item progress for browse detail", "error", err)
		rows = nil
	}
	view.Practiced = len(rows) > 0
	view.Rows = browseItemProgressRows(rows, time.Now())

	marks := p.Scheduler().MarksFor(ctx, userID)
	view.Mark = shownMark(marks[key], view.Practiced)
	view.MnemonicAllowed = p.mnemonics.Allowed(ctx, userID, key, view.Mark)
	view.Mnemonic = p.mnemonics.Saved(r, userID, key)
	return view, true
}

func shownMark(mark string, practiced bool) string {
	if mark == domain.MarkNext && practiced {
		return ""
	}
	return mark
}

func (p wordPages) serveItem(w http.ResponseWriter, r *http.Request, userID int64) {
	view, found := p.loadItem(r, userID, r.URL.Query().Get("key"))
	if !found {
		webpart.RenderError(w, r, http.StatusNotFound, "not found")
		return
	}

	if err := p.Render(w, r, "browse_item", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render browse item", "error", err)
		webpart.RenderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func browseItemProgressRows(rows []study.Progress, now time.Time) []ProgressRowView {
	if len(rows) == 0 {
		return nil
	}
	byDirection := make(map[string]study.Progress, len(rows))
	for _, p := range rows {
		byDirection[p.Direction] = p
	}
	out := make([]ProgressRowView, 0, len(rows))
	for _, d := range browseItemDirectionOrder {
		p, ok := byDirection[string(d)]
		if !ok {
			continue
		}
		delete(byDirection, string(d))
		out = append(out, ProgressRowView{
			DirectionKey: string(d),
			Direction:    d.Label(),
			Percent:      int(p.Retrievability(now) * 100),
			Correct:      p.Correct,
			Wrong:        p.Wrong,
			Due:          formatDue(p.DueAt),
		})
	}
	rest := make([]string, 0, len(byDirection))
	for d := range byDirection {
		rest = append(rest, d)
	}
	sort.Strings(rest)
	for _, d := range rest {
		p := byDirection[d]
		out = append(out, ProgressRowView{
			DirectionKey: d,
			Direction:    d,
			Percent:      int(p.Retrievability(now) * 100),
			Correct:      p.Correct,
			Wrong:        p.Wrong,
			Due:          formatDue(p.DueAt),
		})
	}
	return out
}

func formatDue(due time.Time) string {
	return due.Local().Format("2006-01-02 15:04")
}
