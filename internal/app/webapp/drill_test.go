package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// A drill missing one of its parts would panic on the first request that
// reaches it, so every registered drill must supply all of them.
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

// The review queue, the retry links and the drill screens reach drills only
// through the registry, so a drill kind missing from it could never be asked.
func TestEveryDrillKindIsRegistered(t *testing.T) {
	h := newTestHandlerWithDB(t)
	for _, kind := range domain.ItemKinds {
		if _, ok := h.drills[kind]; !ok {
			t.Errorf("drill kind %q is not registered", kind)
		}
	}
}

// The review queue refuses the name of a drill this server lacks, so the
// browser names the others from the bootstrap response when one is left out.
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
