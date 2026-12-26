package webapp

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func browseItemGet(t *testing.T, h *Handler, key string) japanese.BrowseItemView {
	t.Helper()
	got := decodeEnvelope[japanese.BrowseItemView](t, serve(t, pageHandler(t, h, "GET browse/item"), "/ui/browse/item?key="+url.QueryEscape(key), nil))
	if got.View != "browse_item" {
		t.Fatalf("view = %q, want browse_item", got.View)
	}
	return got.Data
}

// okuriganaWord finds a catalog word whose (Kanji, Kana) pair splits with a
// trailing okurigana, so the detail page has a stem to put <ruby> over.
func okuriganaWord(t *testing.T) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		affixes, ok := domain.SplitAffixes(w.Kanji, w.Kana)
		if ok && affixes.Suffix != "" {
			return w
		}
	}
	t.Fatal("no okurigana word in the catalog")
	return domain.Word{}
}

func wordWithAudio(t *testing.T, want bool) domain.Word {
	t.Helper()
	for _, w := range testutil.Words() {
		if w.HasAudio() == want {
			return w
		}
	}
	t.Fatalf("no word with HasAudio()=%v in the catalog", want)
	return domain.Word{}
}

func TestBrowseItemFound(t *testing.T) {
	w := firstWord(t, domain.LevelN5)
	got := browseItemGet(t, newTestHandler(t), w.ItemKey())
	if got.Word.ItemKey() != w.ItemKey() || got.Level != string(w.Level) {
		t.Errorf("detail = %+v, want %q at %s", got, w.ItemKey(), w.Level)
	}
	if got.Practiced || len(got.Rows) != 0 {
		t.Errorf("unpracticed word: Practiced %v rows %v", got.Practiced, got.Rows)
	}
}

func TestBrowseItemNotFound(t *testing.T) {
	rec := serveStatus(pageHandler(t, newTestHandler(t), "GET browse/item"), "/ui/browse/item?key="+url.QueryEscape("存在しない語\tないよ"), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown key status = %d, want 404, body: %s", rec.Code, rec.Body.String())
	}
}

func TestBrowseItemOkuriganaRuby(t *testing.T) {
	w := okuriganaWord(t)
	affixes, ok := domain.SplitAffixes(w.Kanji, w.Kana)
	if !ok {
		t.Fatalf("SplitAffixes(%q, %q) lost its split", w.Kanji, w.Kana)
	}
	got := browseItemGet(t, newTestHandler(t), w.ItemKey()).KanjiRuby
	// The stem wears its reading; the visible affixes stay plain.
	if !slices.Contains(got, japanese.RubySegView{Text: affixes.Stem, Reading: affixes.Reading}) || !slices.Contains(got, japanese.RubySegView{Text: affixes.Suffix}) {
		t.Errorf("okurigana word %q ruby = %+v, want stem %q over %q and plain suffix %q", w.Kanji, got, affixes.Stem, affixes.Reading, affixes.Suffix)
	}
}

// 例句不遮蔽: the example keeps every segment the catalog markup carries.
func TestBrowseItemExampleSentenceUnmasked(t *testing.T) {
	var withExample domain.Word
	for _, w := range testutil.Words() {
		if w.ExampleJP != "" && domain.ParseRuby(w.ExampleJP)[0].Reading != "" {
			withExample = w
			break
		}
	}
	if withExample.Kanji == "" {
		t.Skip("no ruby-marked example sentence in the catalog")
	}
	got := browseItemGet(t, newTestHandler(t), withExample.ItemKey()).ExampleRuby
	if want := domain.ParseRuby(withExample.ExampleJP); !slices.Equal(got, want) {
		t.Errorf("example ruby = %+v, want %+v", got, want)
	}
}

func TestBrowseItemAudioOnlyWithClip(t *testing.T) {
	h := newTestHandler(t)
	for _, want := range []bool{true, false} {
		w := wordWithAudio(t, want)
		if got := browseItemGet(t, h, w.ItemKey()); got.HasAudio != want {
			t.Errorf("%q HasAudio = %v, want %v", w.Kanji, got.HasAudio, want)
		}
	}
}

func TestBrowseItemProgressPerDirection(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := context.Background()
	now := time.Now()

	w := firstWord(t, domain.LevelN5)
	due := now.Add(-time.Hour)
	seed := func(direction domain.WordDirection, state fsrs.State, correct, wrong int) {
		t.Helper()
		p := study.Progress{UserID: 0, ItemKind: domain.ItemVocab, ItemKey: w.ItemKey(), Direction: string(direction), State: state, DueAt: due, Correct: correct, Wrong: wrong, LastSeen: now}
		if state != fsrs.New {
			p.Stability, p.Difficulty = 30, 5
		}
		if err := store.Upsert(ctx, p); err != nil {
			t.Fatalf("seed %s progress: %v", direction, err)
		}
	}
	seed(domain.WordKanjiReading, fsrs.Review, 5, 1)
	seed(domain.WordListening, fsrs.New, 1, 3)

	got := browseItemGet(t, h, w.ItemKey())
	if !got.Practiced {
		t.Error("practiced word reports Practiced=false")
	}
	wantDue := due.Local().Format("2006-01-02 15:04")
	// Each direction gets its own row; the two seeded rows must not blur.
	for _, want := range []japanese.ProgressRowView{
		{DirectionKey: string(domain.WordKanjiReading), Direction: domain.WordKanjiReading.Label(), Percent: 100, Correct: 5, Wrong: 1, Due: wantDue},
		{DirectionKey: string(domain.WordListening), Direction: domain.WordListening.Label(), Percent: 0, Correct: 1, Wrong: 3, Due: wantDue},
	} {
		if !slices.Contains(got.Rows, want) {
			t.Errorf("rows = %+v, want %+v", got.Rows, want)
		}
	}
}
