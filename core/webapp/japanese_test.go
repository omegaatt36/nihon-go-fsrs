package webapp

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

func japaneseParams(o japanese.Options, p Params) Params {
	if p.Language.Target == "" {
		p.Language = domain.Japanese
	}
	p.LanguageParts = japanese.Parts(o)
	if p.Drills == nil {
		p.Drills = domain.JapaneseDrills
	}
	return p
}

func newJapaneseHandler(quizzes jpquiz.Quizzes, p Params) (*Handler, error) {
	return newHandler(japaneseParams(japanese.Options{Quizzes: quizzes}, p))
}

func japaneseDigest(catalog *domain.Catalog) practice.DigestOptions {
	return digestOptions(japanese.Parts(japanese.Options{Catalog: catalog})(languageHost{&Handler{}}).Digest, roleplay.Scenarios())
}

func japaneseDrill(t *testing.T, h *Handler, catalog *domain.Catalog, quizzes jpquiz.Quizzes, kind study.ItemKind) webpart.Drill {
	t.Helper()
	for _, d := range japanese.Parts(japanese.Options{Catalog: catalog, Quizzes: quizzes})(languageHost{h}).Drills {
		if d.Kind == kind {
			return d
		}
	}
	t.Fatalf("no Japanese drill %q", kind)
	return webpart.Drill{}
}

func pageNamed(t *testing.T, h *Handler, name string) webpart.Page {
	t.Helper()
	for _, p := range h.pages {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no page %q", name)
	return webpart.Page{}
}

func pageHandler(t *testing.T, h *Handler, request string) http.HandlerFunc {
	t.Helper()
	for _, r := range h.pageRequests() {
		if r.Method+" "+r.Path == request {
			return h.signedIn(r.Serve)
		}
	}
	t.Fatalf("no page serves %q", request)
	return nil
}

func TestLanguagePagesFollowTheLanguage(t *testing.T) {
	japaneseApp := newTestHandlerWithDB(t)
	other, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord)
	for _, name := range []string{"mock", "grammar", "browse", "browse/item", "reading", "exam-plan"} {
		for _, tt := range []struct {
			app        string
			h          *Handler
			page, data int
		}{
			{"Japanese", japaneseApp, http.StatusOK, http.StatusUnauthorized},
			{"another language", other, http.StatusNotFound, http.StatusNotFound},
		} {
			t.Run(tt.app+" "+name, func(t *testing.T) {
				mux := http.NewServeMux()
				tt.h.devMode = false
				tt.h.registerRoutes(mux)
				for path, want := range map[string]int{"/ui/" + name: tt.page, "/ui/api/" + name: tt.data} {
					rec := httptest.NewRecorder()
					mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
					if rec.Code != want {
						t.Errorf("GET %s = %d, want %d", path, rec.Code, want)
					}
				}
			})
		}
	}
}

func levelKeys(h *Handler, sets ...domain.WordSet) []string {
	var keys []string
	for _, level := range h.wordLevels {
		if len(sets) == 0 || slices.Contains(sets, domain.WordSet(level.ID)) {
			keys = append(keys, level.Keys...)
		}
	}
	return keys
}
