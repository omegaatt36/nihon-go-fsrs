package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// newOpenGrammarHandler serves a catalog whose only grammar is the built-in
// open N5 points, with no course store at all, as a fresh install would run.
func newOpenGrammarHandler(t *testing.T) *Handler {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	og, err := domain.NewOpenGrammar(domain.StarterGrammar, []domain.GrammarExampleSet{
		{Key: "open-n5-masu", Examples: []domain.GrammarExample{
			{JA: "毎朝パンを食べます。", EN: "I eat bread every morning.", ZH: "我每天早上吃麵包。", ID: 1},
			{JA: "夜は本を読みます。", EN: "I read books at night.", ZH: "我晚上看書。", ID: 2},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cat := testutil.Catalog().WithOpenGrammar(og)
	quizzes := practice.BuildQuizzes(cat)
	h, err := newJapaneseHandler(practice.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word}, Params{
		Scheduler: practice.NewScheduler(store),
		Catalog:   cat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	putSession(t, h.sessions, "test-session", 0)
	return h
}

func TestOpenGrammarWithoutCourses(t *testing.T) {
	h := newOpenGrammarHandler(t)
	home := decodeEnvelope[homeView](t, serve(t, h.handleHome, "/ui/api/home", nil)).Data
	if !slices.ContainsFunc(home.Cards, func(c homeCardView) bool { return c.Kind == domain.ItemGrammar }) {
		t.Fatal("home has no grammar card for the open points")
	}

	q := decodeEnvelope[japanese.GrammarQuizView](t, serve(t, h.handleQuiz, "/ui/api/quiz?kind=grammar", nil)).Data
	if q.ItemKey != "open-n5-masu" || q.Lesson != 0 || q.Title != "ます（禮貌現在式）" || q.Answer != "ます" || len(q.Options) != 4 {
		t.Fatalf("question = %+v, want the open ます point in Chinese with four options", q)
	}
	if q.Sentence.Translation != "我每天早上吃麵包。" && q.Sentence.Translation != "我晚上看書。" {
		t.Errorf("translation = %q, want a Chinese clue", q.Sentence.Translation)
	}
	form := url.Values{"kind": {"grammar"}, "key": {q.ItemKey}, "prefix": {q.Sentence.Prefix}, "suffix": {q.Sentence.Suffix}, "zh": {q.Sentence.Translation}, "picked": {q.Answer}}
	res := decodeEnvelope[japanese.GrammarAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", form)).Data
	if !res.Correct || res.Note == "" || res.Pattern != "V-ます" {
		t.Errorf("result = %+v, want a right answer with the explanation", res)
	}

	req := authenticatedTestRequest(http.MethodGet, "/ui/api/quiz?kind=grammar&focus=open-n5-masu", nil)
	req.Header.Set("X-Nihongo-Locale", "en")
	rec := httptest.NewRecorder()
	h.handleQuiz(rec, req)
	en := decodeEnvelope[japanese.GrammarQuizView](t, rec).Data
	if en.Title != "ます (polite present)" || (en.Sentence.Translation != "I eat bread every morning." && en.Sentence.Translation != "I read books at night.") {
		t.Errorf("English question = %+v, want the English explanation and clue", en)
	}

	if rec := serveStatus(h.handleParams, "/ui/api/params?kind=grammar", nil); rec.Code != http.StatusOK {
		t.Errorf("grammar params without a course store: status %d, want 200", rec.Code)
	}
	stats := decodeEnvelope[statsView](t, serve(t, h.handleStats, "/ui/api/stats", nil)).Data
	if !slices.ContainsFunc(stats.Sections, func(s statsSectionView) bool { return s.Kind == domain.ItemGrammar }) {
		t.Error("stats has no grammar section for the open points")
	}
	if got := h.reviewLabel(domain.ItemGrammar, "open-n5-masu"); got != "ます（禮貌現在式）" {
		t.Errorf("review label = %q, want the point's title", got)
	}

	if rec := serveStatus(h.handleQuiz, "/ui/api/quiz?kind=grammar&course=1&lesson=1", nil); rec.Code != http.StatusNotImplemented {
		t.Errorf("course-scoped grammar without a course store: status %d, want 501", rec.Code)
	}
}
