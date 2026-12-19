package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func geminiTextReply(t *testing.T, text string) string {
	t.Helper()
	reply, err := json.Marshal(map[string]any{"candidates": []any{map[string]any{"content": map[string]any{"parts": []any{map[string]string{"text": text}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(reply)
}

const mnemonicAnswer = `{"tip":"  みず聽起來像「密集」的水滴。 ","examples":[{"japanese":"水を飲みます。","reading":"みずをのみます。","meaning":"喝水。"},{"japanese":" ","reading":"","meaning":""}]}`

type mnemonicFixture struct {
	h      *Handler
	store  *sqlite.Store
	usage  *fakeAIUsage
	gemini *fakeGemini
	word   domain.Word
}

func newMnemonicFixture(t *testing.T, status int, answer string) mnemonicFixture {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	cat := testutil.Catalog()
	quizzes := practice.BuildQuizzes(cat)
	usage := newFakeAIUsage()
	h, err := newHandler(Params{
		Quiz:          quizzes.Kana,
		WordQuiz:      quizzes.Word,
		VerbQuiz:      quizzes.Verb,
		AdjectiveQuiz: quizzes.Adjective,
		Scheduler:     practice.NewScheduler(store),
		Catalog:       cat,
		Allowlist:     NewAllowlist(""),
		DevMode:       true,
		Sessions:      NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey:  "secret-key",
		AIUsage:       usage,
		WordMnemonics: store,
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	gemini := newFakeGemini(t, status, geminiTextReply(t, answer))
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	return mnemonicFixture{h: h, store: store, usage: usage, gemini: gemini, word: findWord(t, domain.LevelN5)}
}

// miss records wrong answers for the word in one drill.
func (f mnemonicFixture) miss(t *testing.T, kind study.ItemKind, direction string, wrong int) {
	t.Helper()
	now := time.Now()
	if err := f.store.Upsert(context.Background(), study.Progress{
		UserID: 0, ItemKind: kind, ItemKey: f.word.ItemKey(), Direction: direction,
		DueAt: now.Add(time.Hour), Wrong: wrong, LastSeen: now,
	}); err != nil {
		t.Fatalf("seed progress: %v", err)
	}
}

func (f mnemonicFixture) ask(key string) *httptest.ResponseRecorder {
	return serveStatus(f.h.handleWordMnemonic, "/ui/api/mnemonic", url.Values{"key": {key}})
}

func TestWordMnemonicOnlyForWeakCards(t *testing.T) {
	f := newMnemonicFixture(t, http.StatusOK, mnemonicAnswer)
	key := f.word.ItemKey()

	if browseItemGet(t, f.h, key).MnemonicAllowed {
		t.Error("an unpracticed word offers a memory aid")
	}
	if rec := f.ask(key); rec.Code != http.StatusForbidden {
		t.Errorf("unpracticed word: status %d, want 403", rec.Code)
	}
	f.miss(t, domain.ItemVocab, string(domain.WordKanjiReading), 1)
	if rec := f.ask(key); rec.Code != http.StatusForbidden {
		t.Errorf("one miss: status %d, want 403", rec.Code)
	}
	if len(f.usage.days) != 0 {
		t.Errorf("a refused word reserved quota")
	}

	// A second miss in another drill makes it weak: misses add up across drills.
	f.miss(t, domain.ItemVerb, string(domain.FormTe), 1)
	if !browseItemGet(t, f.h, key).MnemonicAllowed {
		t.Fatal("a word missed twice offers no memory aid")
	}
	rec := f.ask(key)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	got := decodeEnvelope[mnemonicView](t, rec)
	if got.View != "word_mnemonic" || got.Data.Tip != "みず聽起來像「密集」的水滴。" || len(got.Data.Examples) != 1 {
		t.Errorf("response = %q %+v, want the trimmed tip and the one non-empty example", got.View, got.Data)
	}
	if f.usage.total(domain.AIMnemonic) != 1 {
		t.Errorf("counted %d memory aids, want 1", f.usage.total(domain.AIMnemonic))
	}
	prompt := modelPrompt(t, f.gemini)
	if !strings.Contains(prompt, f.word.Kanji) || !strings.Contains(prompt, f.word.Kana) {
		t.Errorf("prompt lacks the catalog word: %s", prompt)
	}

	saved := browseItemGet(t, f.h, key).Mnemonic
	if saved == nil || saved.Tip != got.Data.Tip {
		t.Errorf("detail page shows %+v, want the saved aid", saved)
	}
}

func TestWordMnemonicForWordMarkedWeak(t *testing.T) {
	f := newMnemonicFixture(t, http.StatusOK, mnemonicAnswer)
	if err := f.store.Mark(context.Background(), 0, f.word.ItemKey(), domain.MarkWeak); err != nil {
		t.Fatal(err)
	}
	if rec := f.ask(f.word.ItemKey()); rec.Code != http.StatusOK {
		t.Errorf("status %d, want 200", rec.Code)
	}
}

func TestWordMnemonicFailures(t *testing.T) {
	tests := []struct {
		name   string
		status int
		answer string
	}{
		{"model error", http.StatusInternalServerError, mnemonicAnswer},
		{"not JSON", http.StatusOK, "a hook"},
		{"no tip", http.StatusOK, `{"tip":" ","examples":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMnemonicFixture(t, tt.status, tt.answer)
			f.miss(t, domain.ItemVocab, string(domain.WordKanjiReading), 2)
			if rec := f.ask(f.word.ItemKey()); rec.Code != http.StatusBadGateway {
				t.Fatalf("status %d, want 502", rec.Code)
			}
			if got := f.usage.total(domain.AIMnemonic); got != 0 {
				t.Errorf("a failed call kept %d of the quota", got)
			}
			if browseItemGet(t, f.h, f.word.ItemKey()).Mnemonic != nil {
				t.Error("a failed call saved an aid")
			}
		})
	}
}

func TestWordMnemonicUnknownWord(t *testing.T) {
	f := newMnemonicFixture(t, http.StatusOK, mnemonicAnswer)
	if rec := f.ask("無い\tない"); rec.Code != http.StatusNotFound {
		t.Errorf("status %d, want 404", rec.Code)
	}
}

func TestParseMnemonicKeepsAtMostThreeExamples(t *testing.T) {
	answer := `{"tip":"t","examples":[` + strings.Repeat(`{"japanese":"a","reading":"a","meaning":"a"},`, 4) + `{"japanese":"a","reading":"a","meaning":"a"}]}`
	m, err := parseMnemonic(answer, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Examples) != maxMnemonicExamples {
		t.Errorf("kept %d examples, want %d", len(m.Examples), maxMnemonicExamples)
	}
}

func TestReviewLinksWordsToDetail(t *testing.T) {
	h := newTestHandler(t)
	word := findWord(t, domain.LevelN5)
	if got := h.wordDetailHref(domain.ItemVocab, word.ItemKey()); got != "/ui/browse/item?key="+url.QueryEscape(word.ItemKey()) {
		t.Errorf("vocab href = %q", got)
	}
	if got := h.wordDetailHref(domain.ItemKana, "あ"); got != "" {
		t.Errorf("kana href = %q, want none", got)
	}
	if got := h.wordDetailHref(domain.ItemVocab, "無い\tない"); got != "" {
		t.Errorf("unknown word href = %q, want none", got)
	}
}
