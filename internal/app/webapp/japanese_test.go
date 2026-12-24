package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// japaneseParams wires the Japanese app's drills into p the way its server
// does, over quizzes. Params that already list their drills keep them.
func japaneseParams(quizzes practice.Quizzes, p Params) Params {
	p.LanguageParts = japanese.Parts(quizzes)
	if p.Drills == nil {
		p.Drills = domain.JapaneseDrills
	}
	return p
}

func newJapaneseHandler(quizzes practice.Quizzes, p Params) (*Handler, error) {
	return newHandler(japaneseParams(quizzes, p))
}

// japaneseDrill builds one Japanese drill for h over quizzes, to swap in for
// the one it started with.
func japaneseDrill(t *testing.T, h *Handler, quizzes practice.Quizzes, kind study.ItemKind) webpart.Drill {
	t.Helper()
	for _, d := range japanese.Parts(quizzes)(languageHost{h}).Drills {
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

// A page the study language did not bring has no address, neither for the
// browser app nor for its data, and one it brought needs a sign-in.
func TestLanguagePagesFollowTheLanguage(t *testing.T) {
	japaneseApp := newTestHandlerWithDB(t)
	other, _ := newTestHandlerTeaching(t, &englishForMandarin, domain.ItemLessonWord)
	for _, name := range []string{"mock", "grammar"} {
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
