package webapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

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

// handleReadingWords matches a sentence's content words to the JLPT catalog.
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
	seen := map[string]bool{}
	for _, lemma := range lemmas {
		for _, word := range h.catalogMatches(lemma) {
			key := word.ItemKey()
			if seen[key] {
				continue
			}
			seen[key] = true
			var state readingWordState
			if knownOK {
				state = wordState(known, key)
			}
			view.Words = append(view.Words, readingWordView{
				Surface:    lemma.Surface,
				Kanji:      word.Kanji,
				Kana:       word.Kana,
				Summary:    browseSummary(word, requestLocale(r) == "en"),
				Level:      word.Level,
				DetailHref: "/ui/browse/item?key=" + url.QueryEscape(key),
				State:      state,
			})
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

// readingCatalogIndex maps spellings to catalog positions. byKana only lists
// kana readings that belong to a single entry, so a kana-written word never
// gets the gloss of a homophone (かく could be 書く, 描く or 欠く).
type readingCatalogIndex struct {
	words      []domain.Word
	bySpelling map[string][]int
	byKana     map[string]int
}

func newReadingCatalogIndex(words []domain.Word) *readingCatalogIndex {
	idx := &readingCatalogIndex{
		words:      words,
		bySpelling: make(map[string][]int, len(words)),
		byKana:     make(map[string]int, len(words)),
	}
	kanaCount := map[string]int{}
	for i, w := range words {
		for _, spelling := range append([]string{w.Kanji}, w.Alts...) {
			if spelling != "" {
				idx.bySpelling[spelling] = append(idx.bySpelling[spelling], i)
			}
		}
		kanaCount[w.Kana]++
		idx.byKana[w.Kana] = i
	}
	for kana, n := range kanaCount {
		if n > 1 {
			delete(idx.byKana, kana)
		}
	}
	return idx
}

// catalogMatches finds the catalog entries for one lemma. A spelling shared by
// several readings (角: かど, かく, つの; 行く: いく, ゆく) is narrowed by the
// sentence's own reading when that leaves at least one entry.
func (h *Handler) catalogMatches(lemma reading.Lemma) []domain.Word {
	idx := h.readingIdx
	if idx == nil {
		return nil
	}
	for _, spelling := range []string{lemma.Base, lemma.Surface} {
		hits := idx.bySpelling[spelling]
		if len(hits) == 0 {
			continue
		}
		words := make([]domain.Word, 0, len(hits))
		for _, i := range hits {
			words = append(words, idx.words[i])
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
	if !isKanaOnly(lemma.Base) {
		return nil
	}
	if i, ok := idx.byKana[lemma.Base]; ok {
		return []domain.Word{idx.words[i]}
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
