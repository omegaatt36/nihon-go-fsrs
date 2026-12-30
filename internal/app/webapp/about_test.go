package webapp

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestAboutDescribesTheRunningContent(t *testing.T) {
	tests := []struct {
		name             string
		files            []string
		attribution      string
		audioFiles       []string
		audioAttribution string
		audioClips       int
	}{
		{"built-in content only", nil, "", nil, "", 0},
		{"data and audio packs", []string{"ATTRIBUTION.md", "words.json"}, "# Credits\n\n- Sample source", []string{"ATTRIBUTION.audio.md", "audio-manifest.json"}, "# Audio Credits\n\n- Synth", 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			h.packFiles = tt.files
			h.packAttribution = tt.attribution
			h.audioPackFiles = tt.audioFiles
			h.audioPackAttribution = tt.audioAttribution
			h.audioPackClips = tt.audioClips
			rec := httptest.NewRecorder()
			h.handleAbout(rec, httptest.NewRequest(http.MethodGet, "/ui/api/about", nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
			}
			env := decodeEnvelope[aboutView](t, rec)
			if env.View != "about" {
				t.Fatalf("view = %q, want about", env.View)
			}
			got := env.Data
			wantFiles := tt.files
			if wantFiles == nil {
				wantFiles = []string{}
			}
			wantAudioFiles := tt.audioFiles
			if wantAudioFiles == nil {
				wantAudioFiles = []string{}
			}
			if !slices.Equal(got.PackFiles, wantFiles) || got.PackAttribution != tt.attribution {
				t.Errorf("pack = %v %q, want %v %q", got.PackFiles, got.PackAttribution, wantFiles, tt.attribution)
			}
			if !slices.Equal(got.AudioPackFiles, wantAudioFiles) || got.AudioPackAttribution != tt.audioAttribution || got.AudioPackClips != tt.audioClips {
				t.Errorf("audio pack = (%v, %q, %d), want (%v, %q, %d)", got.AudioPackFiles, got.AudioPackAttribution, got.AudioPackClips, wantAudioFiles, tt.audioAttribution, tt.audioClips)
			}
			if cat := testutil.Catalog(); got.Words != len(cat.Words) || got.Kanji != len(cat.Kanji) {
				t.Errorf("counts = %d words %d kanji, want %d %d", got.Words, got.Kanji, len(cat.Words), len(cat.Kanji))
			}
			if n := len(got.Credits); n != len(builtinCredits)+1 || !slices.Equal(got.Credits[:n-1], builtinCredits) || !strings.HasPrefix(got.Credits[n-1].Name, "Kagome") {
				t.Errorf("credits = %+v", got.Credits)
			}
			for _, feed := range got.Reading {
				if feed.Name == "" || feed.License == "" {
					t.Errorf("reading feed without a name or licence: %+v", feed)
				}
			}
			if len(got.Reading) == 0 {
				t.Error("want the remote reading feeds credited")
			}
		})
	}
}

func TestAboutNeedsNoSession(t *testing.T) {
	h := newAuthTestHandler(t, false, "token")
	mux := http.NewServeMux()
	h.registerAPIRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ui/api/about", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 without a session", rec.Code)
	}
}
