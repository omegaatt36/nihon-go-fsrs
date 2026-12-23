package webapp

import (
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// rubySegView is one piece of the detail page's kanji display: plain text, or
// text wearing furigana. It flattens both sources — SplitAffixes for the
// headword's okurigana and ParseRuby for the example sentence — into one shape.
type rubySegView struct {
	Text    string
	Reading string
}

// progressRowView is one direction's row in the detail page's progress table.
type progressRowView struct {
	DirectionKey string
	Direction    string
	// Percent is the direction's recall probability now, floored to a whole percent.
	Percent int
	Correct int
	Wrong   int
	Due     string
}

type browseItemView struct {
	Word     domain.Word
	Level    string
	Mark     string
	HasAudio bool
	// KanjiRuby splits the headword into affix/stem segments so the stem can
	// wear its reading as ruby. Nil when SplitAffixes can't split the pair
	// (kana-only words, loanwords), which then show Kanji plainly.
	KanjiRuby []rubySegView
	// ExampleRuby parses the ruby markup ExampleJP carries. 例句 shows
	// plainly with furigana annotations, never masked.
	ExampleRuby []domain.RubySegment
	ExampleEN   string
	Practiced   bool
	Rows        []progressRowView
	// MnemonicAllowed offers the AI memory aid: AI is open to the learner and
	// this is one of their weak cards.
	MnemonicAllowed bool
	// Mnemonic is the aid the learner asked for earlier, shown even after the
	// word stops being weak.
	Mnemonic *mnemonicView
}

// browseItemDirectionOrder pins the progress table's row order to the practice
// UI's direction sequence instead of the SQL row order, so 漢字 → 読み always
// lists first.
var browseItemDirectionOrder = []domain.WordDirection{
	domain.WordKanjiReading,
	domain.WordReadingMeaning,
	domain.WordMeaningReading,
	domain.WordListening,
	domain.WordListeningWord,
}

// loadBrowseItemView assembles the detail page for one catalog word. Progress
// and marks degrade to nil on load failure, showing 尚未練習; only the mark write path may not degrade.
func (h *Handler) loadBrowseItemView(r *http.Request, userID int64, key string) (browseItemView, bool) {
	ctx := r.Context()
	word, found := h.findWord(r.Context(), userID, key)
	if !found {
		return browseItemView{}, false
	}

	view := browseItemView{
		Word:      word,
		Level:     string(word.Level),
		HasAudio:  word.HasAudio(),
		ExampleEN: word.ExampleEN,
	}
	if affixes, ok := domain.SplitAffixes(word.Kanji, word.Kana); ok {
		view.KanjiRuby = []rubySegView{
			{Text: affixes.Prefix},
			{Text: affixes.Stem, Reading: affixes.Reading},
			{Text: affixes.Suffix},
		}
	}
	if word.ExampleJP != "" {
		view.ExampleRuby = domain.ParseRuby(word.ExampleJP)
	}

	rows, err := h.scheduler.ItemProgress(ctx, userID, domain.ItemVocab, key)
	if err != nil {
		slog.WarnContext(ctx, "failed to load item progress for browse detail", "error", err)
		rows = nil
	}
	view.Practiced = len(rows) > 0
	view.Rows = browseItemProgressRows(rows, time.Now())

	marks := h.scheduler.MarksFor(ctx, userID)
	view.Mark = shownMark(marks[key], view.Practiced)
	view.MnemonicAllowed = h.mnemonicAllowed(ctx, userID, key, view.Mark)
	view.Mnemonic = h.savedMnemonic(r, userID, key)
	return view, true
}

// shownMark hides a request to learn a word next once it is being learned.
func shownMark(mark string, practiced bool) string {
	if mark == domain.MarkNext && practiced {
		return ""
	}
	return mark
}

func (h *Handler) handleBrowseItem(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	view, found := h.loadBrowseItemView(r, userID, r.URL.Query().Get("key"))
	if !found {
		renderError(w, r, http.StatusNotFound, "not found")
		return
	}

	if err := h.render(w, r, "browse_item", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render browse item", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// browseItemProgressRows orders the direction rows for display. When the load
// degraded to nil the view reports the item unpracticed instead —
// practiced-ness is derived from the rows themselves.
func browseItemProgressRows(rows []study.Progress, now time.Time) []progressRowView {
	if len(rows) == 0 {
		return nil
	}
	byDirection := make(map[string]study.Progress, len(rows))
	for _, p := range rows {
		byDirection[p.Direction] = p
	}
	out := make([]progressRowView, 0, len(rows))
	for _, d := range browseItemDirectionOrder {
		p, ok := byDirection[string(d)]
		if !ok {
			continue
		}
		delete(byDirection, string(d))
		out = append(out, progressRowView{
			DirectionKey: string(d),
			Direction:    d.Label(),
			Percent:      int(p.Retrievability(now) * 100),
			Correct:      p.Correct,
			Wrong:        p.Wrong,
			Due:          formatDue(p.DueAt),
		})
	}
	// Any direction this file doesn't know about (a future drill reusing the
	// vocab kind) still deserves a row — sorted after the known ones.
	rest := make([]string, 0, len(byDirection))
	for d := range byDirection {
		rest = append(rest, d)
	}
	sort.Strings(rest)
	for _, d := range rest {
		p := byDirection[d]
		out = append(out, progressRowView{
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

// formatDue renders a row's due time the way the learner reads it: the rows
// round-trip as UTC (RFC3339), the detail table shows local time.
func formatDue(due time.Time) string {
	return due.Local().Format("2006-01-02 15:04")
}
