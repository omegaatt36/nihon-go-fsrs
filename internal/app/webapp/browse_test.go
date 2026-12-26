package webapp

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func browseGet(t *testing.T, h *Handler, query string) japanese.BrowseView {
	t.Helper()
	return decodeEnvelope[japanese.BrowseView](t, serve(t, pageHandler(t, h, "GET browse"), "/ui/browse"+query, nil)).Data
}

func browseRow(v japanese.BrowseView, w domain.Word) (japanese.BrowseRowView, bool) {
	i := slices.IndexFunc(v.Rows, func(r japanese.BrowseRowView) bool { return r.DetailHref == detailHref(w) })
	if i < 0 {
		return japanese.BrowseRowView{}, false
	}
	return v.Rows[i], true
}

func firstWord(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.Level == level {
			return w
		}
	}
	t.Fatalf("no word at level %s", level)
	return domain.Word{}
}

// uniqueWord finds a level word whose Kanji and Kana appear in no other
// catalog entry, so a keyword search pinpoints exactly that row.
func uniqueWord(t *testing.T, level domain.JLPTLevel) domain.Word {
	t.Helper()
	words := testutil.Words()
	for _, w := range words {
		if w.Level != level || w.Kanji == "" {
			continue
		}
		unique := true
		for _, other := range words {
			if other.ItemKey() == w.ItemKey() {
				continue
			}
			if strings.Contains(other.Kanji, w.Kanji) || strings.Contains(other.Kana, w.Kanji) ||
				strings.Contains(other.Kanji, w.Kana) || strings.Contains(other.Kana, w.Kana) {
				unique = false
				break
			}
		}
		if unique {
			return w
		}
	}
	t.Fatalf("no unique word at level %s", level)
	return domain.Word{}
}

func countAtLevel(level domain.JLPTLevel) int {
	n := 0
	for _, w := range testutil.Words() {
		if w.Level == level {
			n++
		}
	}
	return n
}

func detailHref(w domain.Word) string {
	return "/ui/browse/item?key=" + url.QueryEscape(w.ItemKey())
}

func TestBrowseLevelFilter(t *testing.T) {
	h := newTestHandler(t)

	n5 := firstWord(t, domain.LevelN5)
	n1 := firstWord(t, domain.LevelN1)

	page := browseGet(t, h, "?set=n5")
	if _, ok := browseRow(page, n5); !ok {
		t.Errorf("set=n5 list missing N5 word %q", n5.Kanji)
	}
	if _, ok := browseRow(page, n1); ok {
		t.Errorf("set=n5 list leaked N1 word %q", n1.Kanji)
	}
	if _, ok := browseRow(browseGet(t, h, "?set=all"), n1); !ok {
		t.Errorf("set=all list missing N1 word %q", n1.Kanji)
	}
}

func TestBrowseKeywordSearch(t *testing.T) {
	h := newTestHandler(t)
	w := uniqueWord(t, domain.LevelN5)
	for _, q := range []string{w.Kana, w.Kanji} {
		if _, ok := browseRow(browseGet(t, h, "?q="+url.QueryEscape(q)), w); !ok {
			t.Errorf("search %q did not match word %q", q, w.ItemKey())
		}
	}

	dictionaryWord := domain.Word{Kanji: "辞書", Kana: "じしょ", English: "dictionary"}
	for _, q := range []string{"字典", "dictionary", "DICTIONARY"} {
		if _, ok := browseRow(browseGet(t, h, "?set=n5&q="+url.QueryEscape(q)), dictionaryWord); !ok {
			t.Errorf("gloss search %q did not match 辞書", q)
		}
	}
}

func TestBrowseEmptyResult(t *testing.T) {
	got := browseGet(t, newTestHandler(t), "?q="+url.QueryEscape("この一語は词库里絶対存在しない"))
	if len(got.Rows) != 0 || got.Total != 0 {
		t.Errorf("empty search = %d rows of %d, want none", len(got.Rows), got.Total)
	}
}

func TestBrowsePaginationPreservesFilters(t *testing.T) {
	const pageSize = 50
	h := newTestHandler(t)

	first := browseGet(t, h, "?set=n1")
	if len(first.Rows) != pageSize {
		t.Errorf("page 1 of set=n1 rendered %d rows, want %d", len(first.Rows), pageSize)
	}
	if want := "/ui/browse?page=2&set=n1"; first.NextHref != want {
		t.Errorf("next-page href = %q, want %q (filters must ride along)", first.NextHref, want)
	}

	// A keyword + band filter must survive the trip to page 2 unchanged.
	if got, want := browseGet(t, h, "?set=n1&q=あ&band=none").NextHref, "/ui/browse?band=none&page=2&q="+url.QueryEscape("あ")+"&set=n1"; got != want {
		t.Errorf("filtered next-page href = %q, want %q", got, want)
	}

	lastPage := countAtLevel(domain.LevelN1)/pageSize + 1
	last := browseGet(t, h, "?set=n1&page=9999")
	if want := "/ui/browse?page=" + strconv.Itoa(lastPage-1) + "&set=n1"; last.PrevHref != want || last.NextHref != "" {
		t.Errorf("oversized page did not clamp: prev %q next %q, want prev %q and no next", last.PrevHref, last.NextHref, want)
	}
}

func TestBrowseShowsRetentionAndMarks(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := context.Background()
	now := time.Now()

	practiced := firstWord(t, domain.LevelN5)
	if err := store.Upsert(ctx, study.Progress{
		UserID:    0,
		ItemKind:  domain.ItemVocab,
		ItemKey:   practiced.ItemKey(),
		Direction: string(domain.WordKanjiReading),
		State:     fsrs.Review, Stability: 30, Difficulty: 5,
		DueAt:    now,
		LastSeen: now,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
	if err := store.Mark(ctx, 0, practiced.ItemKey(), domain.MarkWeak); err != nil {
		t.Fatalf("seed mark: %v", err)
	}

	page := browseGet(t, h, "?set=n5")
	row, ok := browseRow(page, practiced)
	if !ok || !row.Practiced || row.Percent != 100 || row.Mark != domain.MarkWeak {
		t.Errorf("practiced row = %+v, want 100%% recall and a weak mark", row)
	}
	if !slices.ContainsFunc(page.Rows, func(r japanese.BrowseRowView) bool { return !r.Practiced }) {
		t.Error("browse list has no unpracticed row")
	}
}

func TestBrowseBandFilter(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := context.Background()
	now := time.Now()

	practiced := firstWord(t, domain.LevelN5)
	if err := store.Upsert(ctx, study.Progress{
		UserID:    0,
		ItemKind:  domain.ItemVocab,
		ItemKey:   practiced.ItemKey(),
		Direction: string(domain.WordReadingMeaning),
		State:     fsrs.Review, Stability: 30, Difficulty: 5,
		DueAt:    now,
		LastSeen: now,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
	q := url.QueryEscape(practiced.Kanji)

	// A just-reviewed word has full recall, so it sits in the top band only.
	top := strconv.Itoa(study.RetentionBands - 1)
	if row, ok := browseRow(browseGet(t, h, "?set=n5&q="+q+"&band="+top), practiced); !ok || row.Percent != 100 {
		t.Errorf("band=%s row = %+v (found %v), want the just-reviewed word at 100%%", top, row, ok)
	}

	others := []string{"none"}
	for i := range study.RetentionBands - 1 {
		others = append(others, strconv.Itoa(i))
	}
	for _, band := range others {
		if _, ok := browseRow(browseGet(t, h, "?set=n5&q="+q+"&band="+band), practiced); ok {
			t.Errorf("band=%s filter still lists the top-band word %q", band, practiced.Kanji)
		}
	}
}
