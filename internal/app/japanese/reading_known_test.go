package japanese

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/passage"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestArticleKnownWordsCountsMasteredWordsAndLeavesOutNames(t *testing.T) {
	rd := readingPages{reader: reading.New(), index: newReadingCatalogIndex(testutil.Words())}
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

	got, err := rd.articleKnownWords(article("田中さんは新聞を読みました。学校へ行きました。"), learnerIndex{rd.index}, words("新聞\tしんぶん", "読む\tよむ"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 4 || got.Known != 2 || got.Pct != 50 || got.Readable {
		t.Errorf("known words = %+v, want 2 of 4 words, the name 田中 left out", got)
	}

	all := words("新聞\tしんぶん", "読む\tよむ", "学校\tがっこう", "行く\tいく")
	got, err = rd.articleKnownWords(article(strings.Repeat("新聞を読みました。学校へ行きました。", 3)), learnerIndex{rd.index}, all)
	if err != nil {
		t.Fatal(err)
	}
	if got.Words != 12 || got.Pct != 100 || !got.Readable {
		t.Errorf("known words = %+v, want every word known and the passage readable", got)
	}

	got, err = rd.articleKnownWords(article("新聞を読みました。"), learnerIndex{rd.index}, all)
	if err != nil {
		t.Fatal(err)
	}
	if got.Pct != 100 || got.Readable {
		t.Errorf("known words = %+v, want a passage of two words too short to call readable", got)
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
		state passage.WordState
	}{
		{"none met", progress.Words{}, easy, passage.WordNew},
		{"one asked for", progress.Words{Marks: map[string]string{formal.ItemKey(): domain.MarkNext}}, formal, passage.WordNext},
		{"one met", progress.Words{Introduced: map[string]struct{}{formal.ItemKey(): {}}, Marks: map[string]string{easy.ItemKey(): domain.MarkNext}}, formal, passage.WordMet},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, state := pickMatch(matches, tt.words)
			if got.Kana != tt.want.Kana || state != tt.state {
				t.Errorf("got %s %q, want %s %q", got.Kana, state, tt.want.Kana, tt.state)
			}
		})
	}
}

func TestEveryBuiltInPassageCanBecomeReadable(t *testing.T) {
	learned := map[string]struct{}{}
	for _, w := range domain.BuiltinWords() {
		learned[w.ItemKey()] = struct{}{}
	}
	rd := readingPages{reader: reading.New(), index: newReadingCatalogIndex(domain.BuiltinWords())}
	feed, err := rd.reader.Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range feed.Articles {
		got, err := rd.articleKnownWords(a, learnerIndex{rd.index}, progress.Words{Learned: learned})
		if err != nil {
			t.Fatal(err)
		}
		if !got.Readable {
			t.Errorf("%s stays at %d%% with every built-in word learned", a.Title, got.Pct)
		}
	}
}

func TestArticleKnownWordsCountsAKnownHomophone(t *testing.T) {
	rd := readingPages{reader: reading.New()}
	index := learnerIndex{newReadingCatalogIndex([]domain.Word{
		{Kanji: "或る", Kana: "ある", Level: domain.LevelN3},
		{Kanji: "在る", Kana: "ある", Level: domain.LevelN5},
		{Kanji: "有る", Kana: "ある", Level: domain.LevelN5},
	})}
	article := reading.Article{Sentences: [][]domain.RubySegment{{{Text: "あります。"}}}}
	for _, tc := range []struct {
		name    string
		learned string
		known   int
	}{
		{"one of the easiest", "有る\tある", 1},
		{"only a harder one", "或る\tある", 0},
		{"none", "本\tほん", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := rd.articleKnownWords(article, index, progress.Words{Learned: map[string]struct{}{tc.learned: {}}})
			if err != nil {
				t.Fatal(err)
			}
			if got.Words != 1 || got.Known != tc.known || got.New != 0 {
				t.Errorf("known words = %+v, want %d of 1 and nothing to queue, as the text does not say which one it means", got, tc.known)
			}
		})
	}
}

func TestFrequentWordsAreADozenAndTheEasiestFirstAmongEquals(t *testing.T) {
	words := articleWords{KnownWords: passage.KnownWords{Words: longTextWords}}
	for i := range frequentWords + 3 {
		words.offered = append(words.offered, &offeredWord{word: domain.Word{Kana: strings.Repeat("あ", i+1), Level: domain.LevelN3}, count: frequentAtLeast})
	}
	easy := &offeredWord{word: domain.Word{Kana: "い", Level: domain.LevelN5}, count: frequentAtLeast}
	words.offered = append(words.offered, easy)
	got := words.frequent()
	if len(got) != frequentWords || got[0] != easy {
		t.Errorf("frequent words = %d starting with %+v, want %d starting with the N5 one", len(got), got[0], frequentWords)
	}
	if words.offered[len(words.offered)-1] != easy {
		t.Error("ranking the frequent words reordered the ones in reading order")
	}
}
