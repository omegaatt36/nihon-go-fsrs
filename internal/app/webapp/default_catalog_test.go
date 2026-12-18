package webapp

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

func TestDefaultCatalogDegradesGracefully(t *testing.T) {
	h, quizzes := newDefaultCatalogHandler(t)
	if quizzes.Particle != nil || quizzes.Cloze != nil {
		t.Fatalf("expected nil Particle/Cloze quizzes for DefaultCatalog, got %+v", quizzes)
	}

	mux := http.NewServeMux()
	h.registerRoutes(mux)

	for _, path := range []string{
		"/ui/api/home",
		"/ui/api/params?kind=kana",
		"/ui/api/params?kind=vocab",
		"/ui/api/stats",
		"/ui/api/review",
	} {
		if rec := serve(t, mux.ServeHTTP, path, nil); rec.Code != http.StatusOK {
			t.Errorf("GET %s = %d: %s", path, rec.Code, rec.Body.String())
		}
	}

	home := decodeEnvelope[homeView](t, serve(t, mux.ServeHTTP, "/ui/api/home", nil)).Data
	if slices.ContainsFunc(home.Cards, func(c homeCardView) bool {
		return c.Kind == domain.ItemParticle || c.Kind == domain.ItemCloze || c.Kind == domain.ItemGrammar
	}) {
		t.Errorf("unexpected optional drill cards in %+v", home.Cards)
	}

	emptyCat := domain.NewCatalog(nil, nil, nil, nil, nil)
	emptyHandler, err := newHandler(Params{
		Catalog:   emptyCat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
	})
	if err != nil {
		t.Fatalf("empty newHandler: %v", err)
	}
	t.Cleanup(func() { emptyHandler.sessions.Close() })

	if wp := emptyHandler.wordPath(progress.Words{}, false, 10); wp.Show {
		t.Errorf("wordPath(ok=false).Show = true, want false")
	}
	if wp := emptyHandler.wordPath(progress.Words{}, true, 10); wp.Show {
		t.Errorf("wordPath with empty catalog.Show = true, want false")
	}
}

// newDefaultCatalogHandler serves the built-in catalog alone, as a fresh
// install with no Data Pack does, over an in-memory store.
func newDefaultCatalogHandler(t *testing.T) (*Handler, practice.Quizzes) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	cat := domain.DefaultCatalog()
	quizzes := practice.BuildQuizzes(cat)
	h, err := newHandler(Params{
		Quiz:          quizzes.Kana,
		WordQuiz:      quizzes.Word,
		VerbQuiz:      quizzes.Verb,
		AdjectiveQuiz: quizzes.Adjective,
		ParticleQuiz:  quizzes.Particle,
		ClozeQuiz:     quizzes.Cloze,
		KanjiQuiz:     quizzes.Kanji,
		Scheduler:     practice.NewScheduler(store),
		Courses:       store,
		Catalog:       cat,
		Allowlist:     NewAllowlist(""),
		DevMode:       true,
		Sessions:      NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { h.sessions.Close() })
	putSession(t, h.sessions, "test-session", 0)
	return h, quizzes
}
