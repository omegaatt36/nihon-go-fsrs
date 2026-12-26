package webapp

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

// maxLookupRunes bounds one lookup to a long sentence; the reader only sends one sentence at a time.
const maxLookupRunes = 400

type readingWordView struct {
	Surface    string
	Kanji      string
	Kana       string
	Summary    string
	Level      domain.JLPTLevel
	DetailHref string
	// State says whether the learner can still ask to learn the word next;
	// empty when their progress cannot be read.
	State readingWordState `json:",omitempty"`
	// Count is how often a whole article uses the word; zero in the words of one
	// sentence.
	Count int `json:",omitempty"`
}

func newReadingWordView(word domain.Word, surface string, state readingWordState, english bool) readingWordView {
	return readingWordView{
		Surface:    surface,
		Kanji:      word.Kanji,
		Kana:       word.Kana,
		Summary:    wordSummary(word, english),
		Level:      word.Level,
		DetailHref: "/ui/browse/item?key=" + url.QueryEscape(word.ItemKey()),
		State:      state,
	}
}

type readingWordState string

const (
	readingWordNew  readingWordState = "new"
	readingWordNext readingWordState = "next"
	readingWordMet  readingWordState = "met"
)

type readingWordsView struct {
	Words []readingWordView
}

// handleReadingWords matches a sentence's content words to the word list
// and the learner's textbooks.
// It runs the local dictionary only; nothing leaves the server.
func (h *Handler) handleReadingWords(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" || utf8.RuneCountInString(text) > maxLookupRunes {
		renderUserError(w, r, http.StatusBadRequest, localeText(r, "Select a sentence of up to 400 characters.", "請選一句 400 字以內的句子。"))
		return
	}
	lemmas, err := h.reading.Lemmas(text)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to split reading sentence", "error", err)
		renderUserError(w, r, http.StatusInternalServerError, localeText(r, "Could not analyze this sentence right now. Please try again later.", "目前無法分析這一句，請稍後重試。"))
		return
	}
	known, knownOK := h.loadWordProgress(r.Context(), userID)
	view := readingWordsView{Words: []readingWordView{}}
	index, seen := h.learnerIndex(r.Context(), userID), map[string]bool{}
	for _, lemma := range lemmas {
		for _, word := range index.matches(lemma) {
			key := word.ItemKey()
			if seen[key] {
				continue
			}
			seen[key] = true
			var state readingWordState
			if knownOK {
				state = wordState(known, key)
			}
			view.Words = append(view.Words, newReadingWordView(word, lemma.Surface, state, webpart.RequestLocale(r) == "en"))
		}
	}
	if err := h.render(w, r, "reading_words", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reading words", "error", err)
	}
}

func wordState(p progress.Words, key string) readingWordState {
	switch {
	case p.Met(key):
		return readingWordMet
	case p.Marks[key] == domain.MarkNext:
		return readingWordNext
	}
	return readingWordNew
}

// readingCatalogIndex maps spellings and kana readings to word positions.
type readingCatalogIndex struct {
	words      []domain.Word
	bySpelling map[string][]int
	byKana     map[string][]int
}

func newReadingCatalogIndex(words []domain.Word) *readingCatalogIndex {
	idx := &readingCatalogIndex{
		words:      words,
		bySpelling: make(map[string][]int, len(words)),
		byKana:     make(map[string][]int, len(words)),
	}
	for i, w := range words {
		for _, spelling := range append([]string{w.Kanji}, w.Alts...) {
			if spelling != "" {
				idx.bySpelling[spelling] = append(idx.bySpelling[spelling], i)
			}
		}
		idx.byKana[w.Kana] = append(idx.byKana[w.Kana], i)
	}
	return idx
}

func (idx *readingCatalogIndex) at(positions []int) []domain.Word {
	words := make([]domain.Word, 0, len(positions))
	for _, i := range positions {
		words = append(words, idx.words[i])
	}
	return words
}

// matches finds the entries for one lemma. A spelling shared by several
// readings (角: かど, かく, つの; 行く: いく, ゆく) is narrowed by the
// sentence's own reading when that leaves at least one entry. A word written
// in kana that several entries share matches none, so it never gets the gloss
// of a homophone (かく could be 書く, 描く or 欠く); see homophones.
func (idx *readingCatalogIndex) matches(lemma reading.Lemma) []domain.Word {
	for _, spelling := range []string{lemma.Base, lemma.Surface} {
		words := idx.at(idx.bySpelling[spelling])
		if len(words) == 0 {
			continue
		}
		if len(words) > 1 && lemma.Reading != "" {
			var narrowed []domain.Word
			for _, w := range words {
				if readingFits(w.Kana, lemma) {
					narrowed = append(narrowed, w)
				}
			}
			if len(narrowed) > 0 {
				return narrowed
			}
		}
		return words
	}
	if words := idx.byKana[lemma.Base]; len(words) == 1 && isKanaOnly(lemma.Base) {
		return idx.at(words)
	}
	return nil
}

// homophones returns the easiest entries a lemma written in kana could be,
// such as 在る and 有る for ある. A harder one (或る) is left out, since a
// learner's text rarely means it.
func (idx *readingCatalogIndex) homophones(lemma reading.Lemma) []domain.Word {
	if !isKanaOnly(lemma.Base) {
		return nil
	}
	words := idx.at(idx.byKana[lemma.Base])
	if len(words) == 0 {
		return nil
	}
	// N5 is the easiest level, so the greatest name.
	easiest := slices.MaxFunc(words, func(a, b domain.Word) int { return cmp.Compare(a.Level, b.Level) }).Level
	return slices.DeleteFunc(words, func(w domain.Word) bool { return w.Level != easiest })
}

// learnerIndex looks words up in the word list first, then among the words
// only the learner's textbooks have.
type learnerIndex []*readingCatalogIndex

func (h *Handler) learnerIndex(ctx context.Context, userID int64) learnerIndex {
	index := learnerIndex{h.readingIdx}
	if own := h.ownWords(ctx, userID); len(own) > 0 {
		index = append(index, newReadingCatalogIndex(own))
	}
	return index
}

func (x learnerIndex) matches(lemma reading.Lemma) []domain.Word {
	return x.first(lemma, (*readingCatalogIndex).matches)
}

func (x learnerIndex) homophones(lemma reading.Lemma) []domain.Word {
	return x.first(lemma, (*readingCatalogIndex).homophones)
}

func (x learnerIndex) first(lemma reading.Lemma, find func(*readingCatalogIndex, reading.Lemma) []domain.Word) []domain.Word {
	for _, idx := range x {
		if words := find(idx, lemma); len(words) > 0 {
			return words
		}
	}
	return nil
}

// readingFits compares an entry's reading with the written text's. An
// inflected word (行き) only shares the stem, so the entry's last kana is dropped.
func readingFits(kana string, lemma reading.Lemma) bool {
	if lemma.Surface == lemma.Base {
		return kana == lemma.Reading
	}
	runes := []rune(kana)
	if len(runes) < 2 {
		return false
	}
	return strings.HasPrefix(lemma.Reading, string(runes[:len(runes)-1]))
}

func isKanaOnly(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if !unicode.In(c, unicode.Hiragana, unicode.Katakana) && c != 'ー' {
			return false
		}
	}
	return true
}

func wordSummary(w domain.Word, english bool) string {
	if gloss := w.Gloss(english); gloss != "" {
		return gloss
	}
	return w.English
}
