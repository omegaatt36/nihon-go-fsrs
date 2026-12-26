package webapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func decodeMarkResponse(t *testing.T, body string) japanese.BrowseItemView {
	t.Helper()
	rec := httptest.NewRecorder()
	rec.Body.WriteString(body)
	got := decodeEnvelope[japanese.BrowseItemView](t, rec)
	if got.View != "browse_item" {
		t.Fatalf("mark response view = %q, want browse_item", got.View)
	}
	return got.Data
}

func browseMarkPost(t *testing.T, h *Handler, key, mark string) (int, string) {
	t.Helper()
	form := url.Values{"key": {key}, "mark": {mark}}
	req := authenticatedTestRequest(http.MethodPost, "/ui/browse/item/mark", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	pageHandler(t, h, "POST browse/item/mark")(rec, req)
	return rec.Code, rec.Body.String()
}

// seedVocabProgress writes one review-state progress row per direction, so a
// weak reset has something to pull down.
func seedVocabProgress(t *testing.T, store *sqlite.Store, key string, directions ...domain.WordDirection) {
	t.Helper()
	ctx := context.Background()
	now := time.Now()
	for _, d := range directions {
		if err := store.Upsert(ctx, study.Progress{
			UserID:    0,
			ItemKind:  domain.ItemVocab,
			ItemKey:   key,
			Direction: string(d),
			State:     fsrs.Review, Stability: 30, Difficulty: 5,
			DueAt:    now.Add(24 * time.Hour),
			Correct:  5,
			Wrong:    1,
			LastSeen: now,
		}); err != nil {
			t.Fatalf("seed %s progress: %v", d, err)
		}
	}
}

func progressRows(t *testing.T, store *sqlite.Store, key string) []study.Progress {
	t.Helper()
	rows, err := store.ItemProgress(context.Background(), 0, domain.ItemVocab, key)
	if err != nil {
		t.Fatalf("ItemProgress: %v", err)
	}
	return rows
}

func userMark(t *testing.T, store *sqlite.Store, key string) (string, bool) {
	t.Helper()
	marks, err := store.MarksFor(context.Background(), 0)
	if err != nil {
		t.Fatalf("MarksFor: %v", err)
	}
	m, ok := marks[key]
	return m, ok
}

func TestMarkKnownLeavesProgressUntouched(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading, domain.WordListening)

	code, body := browseMarkPost(t, h, key, domain.MarkKnown)
	if code != http.StatusOK {
		t.Fatalf("mark known status = %d, body: %s", code, body)
	}
	if mark, _ := userMark(t, store, key); mark != domain.MarkKnown {
		t.Fatalf("mark = %q, want known", mark)
	}
	// a known mark never touches memory state; the learner's FSRS
	// state must survive byte-for-byte in case the mark is later removed.
	rows := progressRows(t, store, key)
	if len(rows) != 2 {
		t.Fatalf("progress rows = %d, want 2", len(rows))
	}
	for _, p := range rows {
		if p.State != fsrs.Review || p.Stability != 30 || p.Correct != 5 || p.Wrong != 1 {
			t.Errorf("direction %s progress mutated: %+v", p.Direction, p)
		}
	}
	if got := decodeMarkResponse(t, body); got.Mark != domain.MarkKnown {
		t.Errorf("response mark = %q, want known", got.Mark)
	}
}

func TestLearnNextShowsUntilTheWordIsPracticed(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	key := firstWord(t, domain.LevelN5).ItemKey()
	code, body := browseMarkPost(t, h, key, domain.MarkNext)
	if code != http.StatusOK || decodeMarkResponse(t, body).Mark != domain.MarkNext {
		t.Fatalf("mark next = %d %s, want the mark shown", code, body)
	}
	seedVocabProgress(t, store, key, domain.WordKanjiReading)
	got := decodeEnvelope[japanese.BrowseItemView](t, serve(t, pageHandler(t, h, "GET browse/item"), "/ui/browse/item?key="+url.QueryEscape(key), nil)).Data
	if got.Mark != "" || !got.Practiced {
		t.Errorf("practiced word shows mark %q, want none", got.Mark)
	}
}

func TestForgottenResetsAllDirectionsInOneTx(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordListening)

	code, body := browseMarkPost(t, h, key, "forgotten")
	if code != http.StatusOK {
		t.Fatalf("mark weak status = %d, body: %s", code, body)
	}
	if mark, _ := userMark(t, store, key); mark != domain.MarkWeak {
		t.Fatalf("mark = %q, want weak", mark)
	}
	rows := progressRows(t, store, key)
	if len(rows) != 3 {
		t.Fatalf("progress rows = %d, want 3", len(rows))
	}
	for _, p := range rows {
		// every vocab direction returns to a New card due now,
		// while the answer counts are preserved.
		if p.State != fsrs.New || p.Stability != 0 {
			t.Errorf("direction %s state = %v stability = %v, want a reset New card", p.Direction, p.State, p.Stability)
		}
		if p.Correct != 5 || p.Wrong != 1 {
			t.Errorf("direction %s counts changed: %+v", p.Direction, p)
		}
		if p.DueAt.After(time.Now()) || time.Since(p.DueAt) > time.Minute {
			t.Errorf("direction %s due %v is not the mark time", p.Direction, p.DueAt)
		}
	}
	if got := decodeMarkResponse(t, body); got.Mark != domain.MarkWeak {
		t.Errorf("response mark = %q, want weak", got.Mark)
	}
}

func TestMarkWeakIdempotentDoesNotRedateResets(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading)

	if code, _ := browseMarkPost(t, h, key, domain.MarkWeak); code != http.StatusOK {
		t.Fatalf("first weak mark failed")
	}
	first := progressRows(t, store, key)[0]

	time.Sleep(10 * time.Millisecond)
	if code, _ := browseMarkPost(t, h, key, domain.MarkWeak); code != http.StatusOK {
		t.Fatalf("second weak mark failed")
	}
	second := progressRows(t, store, key)[0]

	if !second.DueAt.Equal(first.DueAt) || !second.LastSeen.Equal(first.LastSeen) {
		t.Errorf("re-marking weak re-dated the reset: first %+v, second %+v", first, second)
	}
}

func TestUnmarkKeepsProgressWhereItIs(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading)

	if code, _ := browseMarkPost(t, h, key, "forgotten"); code != http.StatusOK {
		t.Fatalf("weak mark failed")
	}
	if code, _ := browseMarkPost(t, h, key, "unmark"); code != http.StatusOK {
		t.Fatalf("unmark failed")
	}
	if _, marked := userMark(t, store, key); marked {
		t.Fatal("mark survived unmark")
	}
	// unmarking never rewrites history — the resets from the
	// weak mark stay, so the word re-enters selection as it was left.
	rows := progressRows(t, store, key)
	if len(rows) != 1 || rows[0].State != fsrs.New {
		t.Errorf("unmark altered progress: %+v", rows)
	}
}

func TestSwitchForgottenToKnownKeepsResets(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading)

	if code, _ := browseMarkPost(t, h, key, "forgotten"); code != http.StatusOK {
		t.Fatalf("weak mark failed")
	}
	if code, _ := browseMarkPost(t, h, key, domain.MarkKnown); code != http.StatusOK {
		t.Fatalf("switch to known failed")
	}
	if mark, _ := userMark(t, store, key); mark != domain.MarkKnown {
		t.Fatalf("mark = %q, want known (one mark per word)", mark)
	}
	// memory state never moves back on a mark change — the earlier reset stays.
	if rows := progressRows(t, store, key); len(rows) != 1 || rows[0].State != fsrs.New {
		t.Errorf("switching weak→known undid the reset: %+v", rows)
	}
}

func TestSwitchKnownToForgottenAppliesResets(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordListening)

	if code, _ := browseMarkPost(t, h, key, domain.MarkKnown); code != http.StatusOK {
		t.Fatalf("known mark failed")
	}
	if rows := progressRows(t, store, key); len(rows) != 1 || rows[0].State != fsrs.Review {
		t.Fatalf("known mark moved progress: %+v", rows)
	}
	if code, _ := browseMarkPost(t, h, key, "forgotten"); code != http.StatusOK {
		t.Fatalf("switch to weak failed")
	}
	if rows := progressRows(t, store, key); len(rows) != 1 || rows[0].State != fsrs.New {
		t.Errorf("switching known→weak skipped the reset: %+v", rows)
	}
}

// failingApplyRepo fails only the transactional weak apply, so the handler's
// Failure behavior (500, nothing persisted) is exercised at the repo seam.
type failingApplyRepo struct {
	practice.ProgressRepository
}

func (failingApplyRepo) ApplyMarkWithResets(context.Context, int64, string, string, []study.Progress) error {
	return errors.New("boom")
}

func TestForgottenApplyFailureIsErrorNotSuccess(t *testing.T) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	h, err := newJapaneseHandler(practice.Quizzes{Word: practice.NewWordQuiz(testutil.Words())}, Params{
		Catalog:   testutil.Catalog(),
		Scheduler: practice.NewScheduler(failingApplyRepo{store}),
		Allowlist: NewAllowlist(""), DevMode: true,
		Sessions: NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	putSession(t, h.sessions, "test-session", 0)
	t.Cleanup(func() { h.sessions.Close() })

	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading, domain.WordListening)

	code, body := browseMarkPost(t, h, key, "forgotten")
	if code != http.StatusInternalServerError {
		t.Fatalf("failed apply status = %d, want 500, body: %s", code, body)
	}
	// no partial state — the mark must not land either.
	if _, marked := userMark(t, store, key); marked {
		t.Error("mark persisted despite failed apply")
	}
	for _, p := range progressRows(t, store, key) {
		if p.State != fsrs.Review {
			t.Errorf("direction %s reset despite failed apply: state = %v", p.Direction, p.State)
		}
	}
}

func TestMarkUnmarkWithoutMarkIsNoop(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()

	if code, _ := browseMarkPost(t, h, key, "unmark"); code != http.StatusOK {
		t.Fatalf("unmark of unmarked word status = %d", code)
	}
	if _, marked := userMark(t, store, key); marked {
		t.Fatal("unmark created a mark")
	}
}

func TestMarkRejectsUnknownKeyAndValue(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)

	if code, _ := browseMarkPost(t, h, "存在しない語\tないよ", domain.MarkKnown); code != http.StatusNotFound {
		t.Errorf("unknown key status = %d, want 404", code)
	}
	w := firstWord(t, domain.LevelN5)
	if code, _ := browseMarkPost(t, h, w.ItemKey(), "banana"); code != http.StatusBadRequest {
		t.Errorf("invalid mark status = %d, want 400", code)
	}
}

func TestBrowseListShowsMarks(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	ctx := context.Background()

	words := browseMatchingWords(t, 2)
	if err := store.Mark(ctx, 0, words[0].ItemKey(), domain.MarkKnown); err != nil {
		t.Fatalf("seed known: %v", err)
	}
	if err := store.Mark(ctx, 0, words[1].ItemKey(), domain.MarkWeak); err != nil {
		t.Fatalf("seed weak: %v", err)
	}

	page := browseGet(t, h, "")
	for i, want := range []string{domain.MarkKnown, domain.MarkWeak} {
		row, ok := browseRow(page, words[i])
		if !ok || row.Mark != want {
			t.Errorf("row for %q = %+v (found %v), want mark %q", words[i].ItemKey(), row, ok, want)
		}
	}
}

func TestBrowseDetailShowsMark(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	if err := store.Mark(context.Background(), 0, w.ItemKey(), domain.MarkWeak); err != nil {
		t.Fatalf("seed weak: %v", err)
	}
	if got := browseItemGet(t, h, w.ItemKey()).Mark; got != domain.MarkWeak {
		t.Errorf("marked word Mark = %q, want weak", got)
	}
	if got := browseItemGet(t, h, firstWord(t, domain.LevelN4).ItemKey()).Mark; got != "" {
		t.Errorf("unmarked word Mark = %q, want none", got)
	}
}

// unmarking must send the word back into selection. This crosses the
// whole stack — handler POST unmarks in the real store, the scheduler's
// VocabFilter reads it back, and the word re-joins the drill pool.
func TestUnmarkReturnsWordToSelection(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	w := firstWord(t, domain.LevelN5)
	key := w.ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading)

	inPool := func() bool {
		for _, p := range h.scheduler.VocabFilter(context.Background(), 0)(testutil.Words()) {
			if p.ItemKey() == key {
				return true
			}
		}
		return false
	}

	if code, _ := browseMarkPost(t, h, key, domain.MarkKnown); code != http.StatusOK {
		t.Fatalf("known mark failed")
	}
	if inPool() {
		t.Fatal("known-marked word still in selection pool")
	}

	if code, _ := browseMarkPost(t, h, key, "unmark"); code != http.StatusOK {
		t.Fatalf("unmark failed")
	}
	if !inPool() {
		t.Error("unmarked word did not re-enter the selection pool")
	}
}

// browseMatchingWords returns n consecutive catalog words, so tests never
// depend on any single entry's content.
func browseMatchingWords(t *testing.T, n int) []domain.Word {
	t.Helper()
	out := make([]domain.Word, 0, n)
	for _, w := range testutil.Words() {
		out = append(out, w)
		if len(out) == n {
			return out
		}
	}
	t.Fatal("catalog shorter than requested")
	return nil
}

func TestMarkWeakPreservesProgress(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	key := firstWord(t, domain.LevelN5).ItemKey()
	seedVocabProgress(t, store, key, domain.WordKanjiReading)
	before := progressRows(t, store, key)[0]
	if code, body := browseMarkPost(t, h, key, domain.MarkWeak); code != http.StatusOK {
		t.Fatalf("status %d: %s", code, body)
	}
	after := progressRows(t, store, key)[0]
	if after.State != before.State || after.Stability != before.Stability || !after.LastSeen.Equal(before.LastSeen) || !after.DueAt.Equal(before.DueAt) {
		t.Fatalf("weak mark changed progress: before %+v, after %+v", before, after)
	}
}
