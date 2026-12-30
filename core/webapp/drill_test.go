package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestRegisteredDrillsAreComplete(t *testing.T) {
	h := newTestHandlerWithDB(t)
	for kind, d := range h.drills {
		t.Run(string(kind), func(t *testing.T) {
			if d.Kind != kind {
				t.Errorf("registered under %q but names %q", kind, d.Kind)
			}
			if !slices.Contains(domain.ItemKinds, kind) {
				t.Errorf("%q is not in domain.ItemKinds", kind)
			}
			if d.Title == "" || d.TitleEN == "" || d.Enabled == nil || d.Available == nil || d.Coverage == nil || d.AgainHref == nil || d.Quiz == nil || d.Answer == nil || d.Askable == nil || d.Ask == nil || d.RetryHref == nil {
				t.Errorf("drill %q leaves a part unset", kind)
			}
		})
	}
}

func TestEveryDrillKindIsRegistered(t *testing.T) {
	h := newTestHandlerWithDB(t)
	for _, kind := range domain.ItemKinds {
		if _, ok := h.drills[kind]; !ok {
			t.Errorf("drill kind %q is not registered", kind)
		}
		if !slices.Contains(reservedKinds, kind) {
			t.Errorf("drill kind %q is not reserved, so an app could bring another drill under it", kind)
		}
	}
}

func TestBootstrapNamesTheDrillsReviewAccepts(t *testing.T) {
	for _, tt := range []struct {
		name   string
		drills []study.ItemKind
		want   []study.ItemKind
	}{
		{"Japanese app", nil, domain.JapaneseDrills},
		{"English app", []study.ItemKind{domain.ItemLessonWord, domain.ItemSentence}, []study.ItemKind{domain.ItemLessonWord, domain.ItemSentence}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerTeaching(t, nil, tt.drills...)
			boot := httptest.NewRecorder()
			h.handleBootstrap(boot, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
			params := url.Values{"kind": {"due"}}
			var got []study.ItemKind
			for _, d := range decodeEnvelope[struct{ Drills []offeredDrillView }](t, boot).Data.Drills {
				got = append(got, d.Kind)
				params.Add("only", string(d.Kind))
			}
			if !slices.Equal(got, tt.want) {
				t.Fatalf("bootstrap drills = %v, want %v", got, tt.want)
			}
			if view := decodeEnvelope[any](t, serve(t, h.handleQuiz, "/ui/quiz?"+params.Encode(), nil)).View; view != "due_unavailable" {
				t.Errorf("review over every offered drill = %q, want the empty queue", view)
			}
		})
	}
}

func TestTheGuideNamesTheReservedKinds(t *testing.T) {
	for _, page := range []string{"../../docs/own-app.md", "../../docs/zh-TW/own-app.md"} {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range reservedKinds {
			if !strings.Contains(string(text), "`"+string(kind)+"`") {
				t.Errorf("%s does not say that %q is taken", page, kind)
			}
		}
	}
}
