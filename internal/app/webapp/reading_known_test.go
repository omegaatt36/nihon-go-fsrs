package webapp

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reading"
)

func TestReadingListMeasuresEachArticle(t *testing.T) {
	h := newTestHandlerWithDB(t)
	got := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=n5", nil)).Data
	if len(got.Feed.Articles) == 0 {
		t.Fatal("the N5 source lists no articles")
	}
	for _, a := range got.Feed.Articles {
		k, ok := got.Known[a.ID]
		if !ok || k.Words == 0 || k.Known != 0 || k.Readable {
			t.Errorf("article %s known words = %+v, %v; want counted words and none known yet", a.ID, k, ok)
		}
	}
	one := decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=n5&id="+got.Feed.Articles[0].ID, nil)).Data
	if id := got.Feed.Articles[0].ID; len(one.Known) != 1 || one.Known[id].New == 0 {
		t.Errorf("article page known words = %+v, want its own with words to learn", one.Known)
	}
}

func TestReadingLearnNextQueuesAPassagesNewWords(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	const id = "n5-04"
	page := func() japanese.KnownWordsView {
		return decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=n5&id="+id, nil)).Data.Known[id]
	}
	post := func(mark string) japanese.KnownWordsView {
		got := decodeEnvelope[japanese.KnownWordsView](t, serve(t, pageHandler(t, h, "POST reading/learn-next"), "/ui/api/reading/learn-next", url.Values{"source": {"n5"}, "id": {id}, "mark": {mark}}))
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
	if undone := post("unmark"); undone.New != before.New || len(undone.Next) != 0 {
		t.Errorf("after taking them back = %+v, want %d new words again", undone, before.New)
	}

	for _, form := range []url.Values{
		{"source": {"n5"}, "id": {"nope"}, "mark": {domain.MarkNext}},
		{"source": {"nope"}, "id": {id}, "mark": {domain.MarkNext}},
	} {
		if rec := serveStatus(pageHandler(t, h, "POST reading/learn-next"), "/ui/api/reading/learn-next", form); rec.Code != http.StatusNotFound {
			t.Errorf("%v: status %d, want 404", form, rec.Code)
		}
	}
	if rec := serveStatus(pageHandler(t, h, "POST reading/learn-next"), "/ui/api/reading/learn-next", url.Values{"source": {"n5"}, "id": {id}, "mark": {domain.MarkKnown}}); rec.Code != http.StatusBadRequest {
		t.Errorf("mark known: status %d, want 400", rec.Code)
	}
}

func TestHomeListsThePassagesReadableNow(t *testing.T) {
	feed, err := reading.New().Load(t.Context(), "n5")
	if err != nil {
		t.Fatal(err)
	}
	passage := feed.Articles[0]
	var words []domain.Word
	for _, sentence := range passage.Sentences {
		lemmas, err := reading.New().Lemmas(domain.PlainSegments(sentence))
		if err != nil {
			t.Fatal(err)
		}
		for _, lemma := range lemmas {
			words = append(words, domain.Word{Kanji: lemma.Base, Kana: lemma.Reading, Level: domain.LevelN5})
		}
	}
	store, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	cat := domain.NewCatalog(words, nil, nil, nil, nil)
	h, err := newJapaneseHandler(jpquiz.BuildQuizzes(cat), Params{
		Scheduler: practice.NewScheduler(store, jpquiz.Policy()),
		Catalog:   cat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	home := func() []webpart.ReadablePassage {
		return decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data.Readable
	}
	if got := home(); len(got) != 0 {
		t.Fatalf("a new learner can read %+v", got)
	}
	for _, w := range words {
		seedVocabProgress(t, store, w.ItemKey(), domain.WordReadingMeaning)
	}
	got := home()
	if len(got) != 1 || got[0].ID != passage.ID || got[0].Title != passage.Title || got[0].Pct < 90 {
		t.Errorf("readable passages = %+v, want only %s", got, passage.Title)
	}
}

func TestReadingFindsTheLearnersTextbookWords(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	const course = `{"book":"課本","lessons":[{"lesson":1,"words":[{"ja":"夜市","kana":"よいち","zh":"夜市"}]}]}`
	serve(t, h.handleCourseImport, "/ui/api/courses/import", url.Values{"data": {course}})

	got := decodeEnvelope[japanese.ReadingWordsView](t, serve(t, pageHandler(t, h, "GET reading/words"), "/ui/api/reading/words?text="+url.QueryEscape("夜市へ行きました。"), nil)).Data
	if len(got.Words) == 0 || got.Words[0].Kanji != "夜市" || got.Words[0].Summary == "" {
		t.Errorf("words = %+v, want the textbook's 夜市 first", got.Words)
	}
}

func TestAWordTheListGainedIsNoLongerTheLearnersOwn(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	importTestCourse(t, h)
	own := func() int {
		words, err := h.loadOwnWords(t.Context(), 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(words)
	}
	if own() != 1 {
		t.Fatalf("own words = %d, want 田中 alone", own())
	}
	h.catalog = domain.NewCatalog([]domain.Word{{Kanji: "田中", Kana: "たなか", Level: domain.LevelN5}}, nil, nil, nil, nil)
	if own() != 0 {
		t.Error("田中 is both in the word list and the learner's own")
	}
}

func TestALongTextOffersTheWordsItRepeatsMost(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	page := func(id string) japanese.ReadingView {
		return decodeEnvelope[japanese.ReadingView](t, serve(t, pageHandler(t, h, "GET reading"), "/ui/api/reading?source=own&id="+id, nil)).Data
	}
	counts := func(v japanese.ReadingView) map[string]int {
		out := map[string]int{}
		for _, w := range v.Frequent {
			out[w.Kanji] = w.Count
		}
		return out
	}
	const rare = "病院へ行きました。"
	long := strings.Repeat("新聞を読みました。", 60) + strings.Repeat("学校で休みました。", 40) + rare
	id := saveOwn(t, h, "", long)

	got := page(id)
	if len(got.Frequent) != 4 || got.Frequent[0].Count != 60 || got.Frequent[2].Count != 40 {
		t.Fatalf("frequent words = %+v, want the four repeated ones, the most repeated first", got.Frequent)
	}
	for _, w := range got.Frequent {
		if w.State != "new" || w.Summary == "" || w.DetailHref == "" {
			t.Errorf("frequent word = %+v, want one to learn, with its meaning and page", w)
		}
	}

	next := decodeEnvelope[japanese.KnownWordsView](t, serve(t, pageHandler(t, h, "POST reading/learn-next"), "/ui/api/reading/learn-next",
		url.Values{"source": {"own"}, "id": {id}, "mark": {domain.MarkNext}, "words": {"frequent"}})).Data
	if len(next.Next) != 4 || next.New == 0 {
		t.Errorf("after learning the frequent ones next = %+v, want four queued and the word used once left alone", next)
	}
	if after := page(id); len(after.Frequent) != 4 || after.Frequent[0].State != "next" {
		t.Errorf("frequent words once queued = %+v, want them to keep their place", after.Frequent)
	}

	if err := store.Mark(t.Context(), 0, "新聞\tしんぶん", domain.MarkKnown); err != nil {
		t.Fatal(err)
	}
	after := page(id)
	if c := counts(after); len(c) != 3 || c["新聞"] != 0 {
		t.Errorf("frequent words = %v, want the known one gone", c)
	}
	if start := after.Article.SavedPct; start == nil || *start != 0 || after.Known[id].Pct <= *start {
		t.Errorf("share when saved = %v, now %d; want it kept from before the word was known", start, after.Known[id].Pct)
	}

	if short := page(saveOwn(t, h, "", strings.Repeat("新聞を読みました。", 10))); len(short.Frequent) != 0 {
		t.Errorf("a short text offers %+v", short.Frequent)
	}
}
