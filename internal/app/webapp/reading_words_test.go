package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestReadingWordsMatchesCatalog(t *testing.T) {
	h := newTestHandler(t)
	got := decodeEnvelope[japanese.ReadingWordsView](t, serve(t, pageHandler(t, h, "GET reading/words"), "/ui/reading/words?text="+url.QueryEscape("私は毎朝、新聞を読んで学校へ行きました。"), nil))
	if got.View != "reading_words" {
		t.Fatalf("view = %q", got.View)
	}
	byKanji := map[string]japanese.ReadingWordView{}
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
	if err := store.Mark(t.Context(), 0, "新聞\tしんぶん", domain.MarkNext); err != nil {
		t.Fatal(err)
	}
	if err := store.Mark(t.Context(), 0, "学校\tがっこう", domain.MarkKnown); err != nil {
		t.Fatal(err)
	}
	seedVocabProgress(t, store, "読む\tよむ", domain.WordReadingMeaning)

	got := decodeEnvelope[japanese.ReadingWordsView](t, serve(t, pageHandler(t, h, "GET reading/words"), "/ui/reading/words?text="+url.QueryEscape("毎朝、新聞を読んで学校へ行きました。"), nil)).Data
	states := map[string]string{}
	for _, w := range got.Words {
		states[w.Kanji] = string(w.State)
	}
	for kanji, want := range map[string]string{"新聞": "next", "学校": "met", "読む": "met", "行く": "new"} {
		if states[kanji] != want {
			t.Errorf("%s state = %q, want %q", kanji, states[kanji], want)
		}
	}
}

func TestReadingWordsRejectsEmptyAndLongText(t *testing.T) {
	h := newTestHandler(t)
	for _, text := range []string{"", "   ", strings.Repeat("あ", 401)} {
		if rec := serveStatus(pageHandler(t, h, "GET reading/words"), "/ui/reading/words?text="+url.QueryEscape(text), nil); rec.Code != http.StatusBadRequest {
			t.Errorf("text of %d runes: status %d", len(text), rec.Code)
		}
	}
}
