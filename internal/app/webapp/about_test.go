package webapp

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestAboutDescribesTheRunningContent(t *testing.T) {
	tests := []struct {
		name        string
		files       []string
		attribution string
	}{
		{"built-in content only", nil, ""},
		{"data pack", []string{"ATTRIBUTION.md", "words.json"}, "# Credits\n\n- Sample source"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newTestHandlerWithStore(t)
			h.packFiles = tt.files
			h.packAttribution = tt.attribution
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
			if !slices.Equal(got.PackFiles, wantFiles) || got.PackAttribution != tt.attribution {
				t.Errorf("pack = %v %q, want %v %q", got.PackFiles, got.PackAttribution, wantFiles, tt.attribution)
			}
			if got.Words != len(h.catalog.Words) || got.Kanji != len(h.catalog.Kanji) {
				t.Errorf("counts = %d words %d kanji, want %d %d", got.Words, got.Kanji, len(h.catalog.Words), len(h.catalog.Kanji))
			}
			if !slices.Equal(got.Credits, builtinCredits) {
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
