package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestArticleKnownWordsCountsMasteredWordsAndLeavesOutNames(t *testing.T) {
	h := newTestHandler(t)
	h.reading = reading.New()
	article := func(text string) reading.Article {
		var sentences [][]domain.RubySegment
		for s := range strings.SplitSeq(text, "。") {
			if s != "" {
				sentences = append(sentences, []domain.RubySegment{{Text: s + "。"}})
			}
		}
		return reading.Article{ID: "a", Sentences: sentences}
	}
	words := func(keys ...string) progress.Words {
		learned := map[string]struct{}{}
		for _, k := range keys {
			learned[k] = struct{}{}
		}
		return progress.Words{Learned: learned}
	}

	got, err := h.articleKnownWords(article("田中さんは新聞を読みました。学校へ行きました。"), words("新聞\tしんぶん", "読む\tよむ"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 4 || got.Known != 2 || got.Pct != 50 || got.Readable {
		t.Errorf("known words = %+v, want 2 of 4 words, the name 田中 left out", got)
	}

	all := words("新聞\tしんぶん", "読む\tよむ", "学校\tがっこう", "行く\tいく")
	got, err = h.articleKnownWords(article(strings.Repeat("新聞を読みました。学校へ行きました。", 3)), all)
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 12 || got.Pct != 100 || !got.Readable {
		t.Errorf("known words = %+v, want every word known and the passage readable", got)
	}

	got, err = h.articleKnownWords(article("新聞を読みました。"), all)
	if err != nil {
		t.Fatal(err)
	}
	if got.Pct != 100 || got.Readable {
		t.Errorf("known words = %+v, want a passage of two words too short to call readable", got)
	}
}

func TestReadingListMeasuresEachArticle(t *testing.T) {
	h := newTestHandlerWithDB(t)
	got := decodeEnvelope[readingView](t, serve(t, h.handleReading, "/ui/api/reading?source=n5", nil)).Data
	if len(got.Feed.Articles) == 0 {
		t.Fatal("the N5 source lists no articles")
	}
	for _, a := range got.Feed.Articles {
		k, ok := got.Known[a.ID]
		if !ok || k.Words == 0 || k.Known != 0 || k.Readable {
			t.Errorf("article %s known words = %+v, %v; want counted words and none known yet", a.ID, k, ok)
		}
	}
	one := decodeEnvelope[readingView](t, serve(t, h.handleReading, "/ui/api/reading?source=n5&id="+got.Feed.Articles[0].ID, nil)).Data
	if id := got.Feed.Articles[0].ID; len(one.Known) != 1 || one.Known[id].New == 0 {
		t.Errorf("article page known words = %+v, want its own with words to learn", one.Known)
	}
}

func TestReadingLearnNextQueuesAPassagesNewWords(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	const id = "n5-04" // 私の毎日
	page := func() knownWordsView {
		return decodeEnvelope[readingView](t, serve(t, h.handleReading, "/ui/api/reading?source=n5&id="+id, nil)).Data.Known[id]
	}
	post := func(mark string) knownWordsView {
		got := decodeEnvelope[knownWordsView](t, serve(t, h.handleReadingLearnNext, "/ui/api/reading/learn-next", url.Values{"source": {"n5"}, "id": {id}, "mark": {mark}}))
		if got.View != "reading_vocabulary" {
			t.Fatalf("view = %q", got.View)
		}
		return got.Data
	}
	const met, known, weak = "起きる\tおきる", "寝る\tねる", "休む\tやすむ"
	seedVocabProgress(t, store, met, domain.WordReadingMeaning)
	for key, mark := range map[string]string{known: domain.MarkKnown, weak: domain.MarkWeak} {
		if err := store.Mark(t.Context(), 0, key, mark); err != nil {
			t.Fatal(err)
		}
	}

	before := page()
	if before.New < 2 || len(before.Next) != 0 {
		t.Fatalf("passage words = %+v, want several new ones and none asked for", before)
	}
	after := post(domain.MarkNext)
	if after.New != 0 || len(after.Next) != before.New {
		t.Errorf("after learning next = %+v, want all %d new words asked for", after, before.New)
	}
	marks, err := store.MarksFor(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if marks[met] != "" || marks[known] != domain.MarkKnown || marks[weak] != domain.MarkNext {
		t.Errorf("marks = %v, want met and known words left alone and the unmet prioritized one asked for", marks)
	}
	if undone := post(markUnmark); undone.New != before.New || len(undone.Next) != 0 {
		t.Errorf("after taking them back = %+v, want %d new words again", undone, before.New)
	}

	for _, form := range []url.Values{
		{"source": {"n5"}, "id": {"nope"}, "mark": {domain.MarkNext}},
		{"source": {"nope"}, "id": {id}, "mark": {domain.MarkNext}},
	} {
		if rec := serveStatus(h.handleReadingLearnNext, "/ui/api/reading/learn-next", form); rec.Code != http.StatusNotFound {
			t.Errorf("%v: status %d, want 404", form, rec.Code)
		}
	}
	if rec := serveStatus(h.handleReadingLearnNext, "/ui/api/reading/learn-next", url.Values{"source": {"n5"}, "id": {id}, "mark": {domain.MarkKnown}}); rec.Code != http.StatusBadRequest {
		t.Errorf("mark known: status %d, want 400", rec.Code)
	}
}

func TestPickMatchTakesOneEntryPerSpelling(t *testing.T) {
	easy := domain.Word{Kanji: "私", Kana: "わたし", Level: domain.LevelN5}
	formal := domain.Word{Kanji: "私", Kana: "わたくし", Level: domain.LevelN4}
	matches := []domain.Word{formal, easy}
	for _, tt := range []struct {
		name  string
		words progress.Words
		want  domain.Word
		state readingWordState
	}{
		{"none met", progress.Words{}, easy, readingWordNew},
		{"one asked for", progress.Words{Marks: map[string]string{formal.ItemKey(): domain.MarkNext}}, formal, readingWordNext},
		{"one met", progress.Words{Introduced: map[string]struct{}{formal.ItemKey(): {}}, Marks: map[string]string{easy.ItemKey(): domain.MarkNext}}, formal, readingWordMet},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, state := pickMatch(matches, tt.words)
			if got.Kana != tt.want.Kana || state != tt.state {
				t.Errorf("got %s %q, want %s %q", got.Kana, state, tt.want.Kana, tt.state)
			}
		})
	}
}

func TestHomeListsThePassagesReadableNow(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	home := func() []readablePassageView {
		return decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data.Readable
	}
	if got := home(); len(got) != 0 {
		t.Fatalf("a new learner can read %+v", got)
	}

	feed, err := h.reading.Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	passage := feed.Articles[0]
	// A word list that covers the passage, as a data pack's does.
	var words []domain.Word
	for _, sentence := range passage.Sentences {
		lemmas, err := h.reading.Lemmas(domain.PlainSegments(sentence))
		if err != nil {
			t.Fatal(err)
		}
		for _, lemma := range lemmas {
			words = append(words, domain.Word{Kanji: lemma.Base, Kana: lemma.Reading, Level: domain.LevelN5})
		}
	}
	h.readingIdx = newReadingCatalogIndex(words)
	for _, w := range words {
		seedVocabProgress(t, store, w.ItemKey(), domain.WordReadingMeaning)
	}
	got := home()
	if len(got) != 1 || got[0].ID != passage.ID || got[0].Title != passage.Title || got[0].Pct < readablePct {
		t.Errorf("readable passages = %+v, want only %s", got, passage.Title)
	}
}
