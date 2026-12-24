package webapp

import (
	"context"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestKanjiQuizRoundTrip(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=read&set=n5", nil))
	if q.View != "kanji_quiz" || q.Data.Direction != domain.KanjiRead || len(q.Data.Options) != 4 {
		t.Fatalf("question = %q %+v, want a four-choice kanji_quiz", q.View, q.Data)
	}
	item, ok := practice.BuildQuizzes(testutil.Catalog()).Kanji.Find(q.Data.ItemKey)
	if !ok || q.Data.Prompt != item.Char || q.Data.Kanji.Char != item.Char || q.Data.Kanji.Speech == "" {
		t.Fatalf("asked %+v, want the kanji shown with its details", q.Data)
	}
	if !strings.Contains(q.Data.NextHref, "kind=kanji") || !strings.Contains(q.Data.NextHref, "set=n5") {
		t.Errorf("next href %q, want direction and set kept", q.Data.NextHref)
	}

	post := func(direction, key, picked string) japanese.KanjiAnswerView {
		form := url.Values{"kind": {"kanji"}, "direction": {direction}, "set": {"n5"}, "key": {key}, "picked": {picked}}
		return decodeEnvelope[japanese.KanjiAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	if got := post("read", q.Data.ItemKey, q.Data.Answer); !got.Correct || got.Answer != q.Data.Answer || got.Speech == "" {
		t.Errorf("correct reading: %+v", got)
	}
	for _, o := range q.Data.Options {
		if !item.Accepts(o) {
			if got := post("read", q.Data.ItemKey, o); got.Correct || !item.Accepts(got.Answer) {
				t.Errorf("wrong reading %q: %+v", o, got)
			}
			break
		}
	}
	if got := post("read", "日", "ジツ"); !got.Correct || got.Answer != "ジツ" {
		t.Errorf("a secondary reading of 日 should count: %+v", got)
	}
	if got := post("pick", "食", "飲"); got.Correct || got.Answer != "食" {
		t.Errorf("wrong pick: %+v", got)
	}
	if got := post("write", "食", "食"); !got.Correct || got.Kanji.MeaningEN == "" {
		t.Errorf("self-graded write: %+v", got)
	}
	bad := serveStatus(h.handleAnswer, "/ui/answer", url.Values{"kind": {"kanji"}, "key": {"nope"}, "picked": {"x"}})
	if bad.Code != 400 {
		t.Errorf("unknown key status %d, want 400", bad.Code)
	}
}

func TestKanjiQuizWriteAndPick(t *testing.T) {
	h := newTestHandler(t)
	w := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=write&set=n5", nil)).Data
	if w.Direction != domain.KanjiWrite || w.Answer != w.Kanji.Char || len(w.Options) != 0 || w.Prompt == "" {
		t.Errorf("write question = %+v, want readings asked with no options", w)
	}
	p := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=pick&set=n5", nil)).Data
	if p.Direction != domain.KanjiPick || len(p.Options) != 4 || !slices.Contains(p.Options, p.Answer) {
		t.Errorf("pick question = %+v", p)
	}
}

func TestKanjiFocusRetryAndLabels(t *testing.T) {
	h := newTestHandler(t)
	q := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=pick&set=n5&focus="+url.QueryEscape("山"), nil))
	if q.Data.ItemKey != "山" || q.Data.Set != domain.SetAllWords {
		t.Errorf("focus question = %+v, want 山 over every level", q.Data)
	}
	if href := h.reviewRetryHref(domain.ItemKanji, "山", string(domain.KanjiWrite), false); !strings.Contains(href, "kind=kanji") || !strings.Contains(href, "direction=write") || !strings.Contains(href, "focus=") {
		t.Errorf("retry href = %q", href)
	}
	if label := h.reviewLabel(domain.ItemKanji, "山"); label != "山（サン・やま）" {
		t.Errorf("review label = %q", label)
	}
}

func TestKanjiDueQueueAndHomeCard(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	now := time.Now()
	seedProgressDue(t, store, domain.ItemKanji, string(domain.KanjiWrite), "川", now.Add(-time.Hour))

	got := decodeEnvelope[japanese.KanjiQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=due", nil))
	if got.View != "kanji_quiz" || got.Data.ItemKey != "川" || got.Data.Direction != domain.KanjiWrite || !got.Data.FromDueQueue {
		t.Fatalf("due question = %+v (view %q), want 川 to write", got.Data, got.View)
	}

	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	idx := slices.IndexFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemKanji })
	if idx < 0 || home.Cards[idx].Title != "漢字" {
		t.Fatalf("home cards %+v, want the kanji drill", home.Cards)
	}
}

func TestKanjiDisabledWithoutQuiz(t *testing.T) {
	h := newTestHandler(t)
	h.drills[domain.ItemKanji] = japaneseDrill(t, h, practice.Quizzes{}, domain.ItemKanji)
	if rec := serveStatus(h.handleQuiz, "/ui/quiz?kind=kanji", nil); rec.Code != 501 {
		t.Errorf("quiz status %d, want 501", rec.Code)
	}
}

func TestKanjiEmptyLevelRendersKanjiUnavailable(t *testing.T) {
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	cat := domain.DefaultCatalog()
	quizzes := practice.BuildQuizzes(cat)
	h, err := newJapaneseHandler(practice.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word, Kanji: quizzes.Kanji}, Params{
		Scheduler: practice.NewScheduler(store),
		Catalog:   cat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { h.sessions.Close() })
	putSession(t, h.sessions, "test-session", 0)

	got := decodeEnvelope[struct{}](t, serve(t, h.handleQuiz, "/ui/quiz?kind=kanji&direction=read&set=n3", nil))
	if got.View != "kanji_unavailable" {
		t.Fatalf("view = %q, want kanji_unavailable for empty N3 kanji level", got.View)
	}
}

func TestKanjiReadWrongAnswerPreservesValidExpectedReading(t *testing.T) {
	h := newTestHandler(t)
	got := decodeEnvelope[japanese.KanjiAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", url.Values{
		"kind":      {"kanji"},
		"direction": {"read"},
		"set":       {"n5"},
		"key":       {"日"},
		"picked":    {"WRONG"},
		"expected":  {"ひ"},
	})).Data
	if got.Correct || got.Answer != "ひ" || got.Speech != "ひ" {
		t.Errorf("wrong read with valid expected = %+v, want Answer=ひ Speech=ひ", got)
	}

	forged := decodeEnvelope[japanese.KanjiAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", url.Values{
		"kind":      {"kanji"},
		"direction": {"read"},
		"set":       {"n5"},
		"key":       {"日"},
		"picked":    {"WRONG"},
		"expected":  {"FORGED"},
	})).Data
	if forged.Correct || forged.Answer != "ニチ" || forged.Speech != "にち" {
		t.Errorf("wrong read with forged expected = %+v, want Answer=ニチ Speech=にち", forged)
	}
}

// A miss on 学 shows its Mandarin reading and the entering-tone rule that
// explains ガク; a right answer shows neither.
func TestKanjiMissShowsTheMandarinHint(t *testing.T) {
	h := newTestHandler(t)
	post := func(picked string) japanese.KanjiAnswerView {
		form := url.Values{"kind": {"kanji"}, "direction": {"pick"}, "set": {"n5"}, "key": {"学"}, "picked": {picked}}
		return decodeEnvelope[japanese.KanjiAnswerView](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
	}
	miss := post("字")
	if miss.Correct || miss.Mandarin == nil || miss.Mandarin.Pinyin != "xué" {
		t.Fatalf("miss = %+v, want the Mandarin reading xué", miss.Mandarin)
	}
	if len(miss.Mandarin.Hints) != 1 || miss.Mandarin.Hints[0].Rule != domain.MandarinEntering || miss.Mandarin.Hints[0].On[0] != "ガク" {
		t.Errorf("hints = %+v, want the entering-tone rule for ガク", miss.Mandarin.Hints)
	}
	if hit := post("学"); !hit.Correct || hit.Mandarin != nil {
		t.Errorf("right answer = %+v, want no Mandarin hint", hit.Mandarin)
	}
}
