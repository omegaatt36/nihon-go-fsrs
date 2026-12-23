package webapp

import (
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
	if one.Known != nil {
		t.Errorf("article page known words = %+v, want none", one.Known)
	}
}
