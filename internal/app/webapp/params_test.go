package webapp

import (
	"net/http"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestParamsNamesTheDrill(t *testing.T) {
	cases := []struct {
		query    string
		wantKind study.ItemKind
	}{
		{"kana", domain.ItemKana},
		{"vocab", domain.ItemVocab},
		{"verb", domain.ItemVerb},
		{"adjective", domain.ItemAdjective},
		// Only a stale or hand-typed URL reaches the fallback.
		{"nonsense", domain.ItemKana},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			h := newTestHandler(t)
			got := decodeEnvelope[paramsView](t, serve(t, h.handleParams, "/ui/params?kind="+tc.query, nil))
			if got.View != "params" || got.Data.Kind != tc.wantKind || got.Data.Title != h.drills[tc.wantKind].Title {
				t.Errorf("params = %q %+v, want the %s drill", got.View, got.Data, tc.wantKind)
			}
		})
	}
}

// The frontend builds the direction picker from the bootstrap labels, so a
// direction missing here strands it before any request fires.
func TestVocabDirectionLabelsIncludeListening(t *testing.T) {
	labels, ok := appLabelsTable["vdir"].(map[domain.WordDirection]string)
	if !ok {
		t.Fatalf("vdir labels have type %T", appLabelsTable["vdir"])
	}
	for _, d := range []domain.WordDirection{domain.WordKanjiReading, domain.WordReadingMeaning, domain.WordMeaningReading, domain.WordListening} {
		if labels[d] == "" {
			t.Errorf("vdir labels lack %s", d)
		}
	}
}

func TestParamsUnconfiguredDrillsAreNotImplemented(t *testing.T) {
	h, err := newJapaneseHandler(practice.Quizzes{}, Params{Allowlist: NewAllowlist(""), DevMode: true, Sessions: NewSessionStore(newMemorySessionRepo())})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	putSession(t, h.sessions, "test-session", 0)
	t.Cleanup(func() { h.sessions.Close() })

	for _, kind := range []string{"vocab", "verb"} {
		t.Run(kind, func(t *testing.T) {
			if rec := serveStatus(h.handleParams, "/ui/params?kind="+kind, nil); rec.Code != http.StatusNotImplemented {
				t.Errorf("handleParams(kind=%s) status = %d, want %d", kind, rec.Code, http.StatusNotImplemented)
			}
		})
	}
}

func TestPreferencesView(t *testing.T) {
	got := decodeEnvelope[preferencesView](t, serve(t, newTestHandler(t).handlePreferences, "/ui/preferences", nil))
	if got.View != "preferences" || !slices.Equal(got.Data.Drills, domain.JapaneseDrills) {
		t.Errorf("view = %q with drills %v, want preferences listing the Japanese drills", got.View, got.Data.Drills)
	}
}
