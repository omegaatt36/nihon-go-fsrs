package webapp

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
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
	emptyHandler, err := newHandler(japaneseParams(japanese.Options{Catalog: emptyCat, Quizzes: jpquiz.Quizzes{}}, Params{
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	}))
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

func newDefaultCatalogHandler(t *testing.T) (*Handler, jpquiz.Quizzes) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	cat := domain.DefaultCatalog()
	quizzes := jpquiz.BuildQuizzes(cat)
	h, err := newHandler(japaneseParams(japanese.Options{Catalog: cat, Quizzes: quizzes}, Params{
		Scheduler: practice.NewScheduler(store, jpquiz.Policy()),
		Courses:   store,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	}))
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { h.sessions.Close() })
	putSession(t, h.sessions, "test-session", 0)
	return h, quizzes
}
