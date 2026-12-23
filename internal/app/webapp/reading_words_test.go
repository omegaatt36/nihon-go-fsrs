package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestReadingWordsMatchesCatalog(t *testing.T) {
	h := newTestHandler(t)
	h.reading = reading.New()
	got := decodeEnvelope[readingWordsView](t, serve(t, h.handleReadingWords, "/ui/reading/words?text="+url.QueryEscape("私は毎朝、新聞を読んで学校へ行きました。"), nil))
	if got.View != "reading_words" {
		t.Fatalf("view = %q", got.View)
	}
	byKanji := map[string]readingWordView{}
	for _, w := range got.Data.Words {
		if _, dup := byKanji[w.Kanji+w.Kana]; dup {
			t.Errorf("%s listed twice", w.Kanji)
		}
		byKanji[w.Kanji+w.Kana] = w
	}
	for _, want := range []struct{ kanji, kana, surface string }{
		{"新聞", "しんぶん", "新聞"},
		{"読む", "よむ", "読ん"},
		{"学校", "がっこう", "学校"},
		{"行く", "いく", "行き"},
	} {
		w, ok := byKanji[want.kanji+want.kana]
		if !ok {
			t.Errorf("%s missing from %+v", want.kanji, got.Data.Words)
			continue
		}
		if w.Surface != want.surface || w.Summary == "" || w.Level == "" || !strings.HasPrefix(w.DetailHref, "/ui/browse/item?key=") {
			t.Errorf("%s = %+v", want.kanji, w)
		}
	}
	if _, ok := byKanji["行くゆく"]; ok {
		t.Error("行き read as いき should not list 行く (ゆく)")
	}
	for _, w := range got.Data.Words {
		if w.Kana == "は" || w.Kana == "を" || w.Kana == "へ" || w.Kana == "ます" || w.Kana == "た" {
			t.Errorf("particle or auxiliary listed: %+v", w)
		}
	}
}

func TestReadingWordsSayWhatCanBeLearnedNext(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	h.reading = reading.New()
	if err := store.Mark(t.Context(), 0, "新聞\tしんぶん", domain.MarkNext); err != nil {
		t.Fatal(err)
	}
	if err := store.Mark(t.Context(), 0, "学校\tがっこう", domain.MarkKnown); err != nil {
		t.Fatal(err)
	}
	seedVocabProgress(t, store, "読む\tよむ", domain.WordReadingMeaning)

	got := decodeEnvelope[readingWordsView](t, serve(t, h.handleReadingWords, "/ui/reading/words?text="+url.QueryEscape("毎朝、新聞を読んで学校へ行きました。"), nil)).Data
	states := map[string]readingWordState{}
	for _, w := range got.Words {
		states[w.Kanji] = w.State
	}
	for kanji, want := range map[string]readingWordState{"新聞": readingWordNext, "学校": readingWordMet, "読む": readingWordMet, "行く": readingWordNew} {
		if states[kanji] != want {
			t.Errorf("%s state = %q, want %q", kanji, states[kanji], want)
		}
	}
}

func TestReadingWordsSkipsAmbiguousKana(t *testing.T) {
	h := newTestHandler(t)
	cases := []struct {
		lemma reading.Lemma
		want  int
	}{
		{reading.Lemma{Surface: "わかる", Base: "わかる"}, 1},
		{reading.Lemma{Surface: "かく", Base: "かく"}, 0},
		{reading.Lemma{Surface: "ぜんぜん", Base: "ぜんぜん"}, 1},
		{reading.Lemma{Surface: "ＸＹＺ", Base: "ＸＹＺ"}, 0},
		{reading.Lemma{Surface: "新聞", Base: "新聞", Reading: "しんぶん"}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.lemma.Base, func(t *testing.T) {
			if got := h.catalogMatches(tc.lemma); len(got) != tc.want {
				t.Fatalf("catalogMatches(%q) = %+v, want %d entries", tc.lemma.Base, got, tc.want)
			}
		})
	}
}

func TestReadingWordsRejectsEmptyAndLongText(t *testing.T) {
	h := newTestHandler(t)
	h.reading = reading.New()
	for _, text := range []string{"", "   ", strings.Repeat("あ", maxLookupRunes+1)} {
		if rec := serveStatus(h.handleReadingWords, "/ui/reading/words?text="+url.QueryEscape(text), nil); rec.Code != http.StatusBadRequest {
			t.Errorf("text of %d runes: status %d", len(text), rec.Code)
		}
	}
}
