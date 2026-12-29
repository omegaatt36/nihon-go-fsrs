package webapp

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEmbeddedFrontendAssetsAreServed(t *testing.T) {
	entry, err := content.ReadFile("frontend/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(entry), "/ui/_app/") || strings.Contains(string(entry), "htmx") {
		t.Fatalf("invalid frontend entry: %s", entry)
	}
	mux := http.NewServeMux()
	serveFrontendAssets(mux)
	scripts, styles, worklets := 0, 0, 0
	err = fs.WalkDir(content, "frontend/_app", func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := content.ReadFile(name)
		if err != nil {
			return err
		}
		if strings.HasSuffix(name, ".js") {
			scripts++
			if strings.Contains(string(b), "registerProcessor") {
				worklets++
			}
			if strings.Contains(string(b), "no available server") {
				t.Errorf("compiler failure text in %s", name)
			}
		}
		if strings.HasSuffix(name, ".css") {
			styles++
		}
		rec := httptest.NewRecorder()
		path := "/ui/" + strings.TrimPrefix(name, "frontend/")
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != 200 || rec.Body.String() != string(b) {
			t.Errorf("asset %s status=%d or content mismatch", path, rec.Code)
		}
		if strings.HasSuffix(name, ".js") && !strings.Contains(rec.Header().Get("Content-Type"), "javascript") {
			t.Errorf("JS content type = %q", rec.Header().Get("Content-Type"))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if scripts == 0 || styles == 0 || worklets == 0 {
		t.Fatalf("missing generated output: scripts=%d styles=%d worklets=%d", scripts, styles, worklets)
	}
}

func TestInstallableAppFilesAreServed(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	mux := http.NewServeMux()
	serveFrontendAssets(mux)
	mux.HandleFunc("GET /ui/manifest.webmanifest", h.serveManifest)
	get := func(t *testing.T, path, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, contentType) {
			t.Errorf("GET %s content type = %q, want %q", path, got, contentType)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
			t.Errorf("GET %s cache control = %q, want no-cache", path, got)
		}
		return rec
	}

	get(t, "/ui/service-worker.js", "text/javascript")
	get(t, "/ui/icons/apple-touch-icon.png", "image/png")
	var manifest struct {
		Name     string `json:"name"`
		Short    string `json:"short_name"`
		StartURL string `json:"start_url"`
		Scope    string `json:"scope"`
		Display  string `json:"display"`
		Icons    []struct {
			Src  string `json:"src"`
			Type string `json:"type"`
		} `json:"icons"`
	}
	rec := get(t, "/ui/manifest.webmanifest", "application/manifest+json")
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.StartURL != "/ui/" || manifest.Scope != "/ui/" || manifest.Display != "standalone" {
		t.Errorf("manifest = %+v, want a standalone app under /ui/", manifest)
	}
	if manifest.Name != "nihon-go-fsrs" || manifest.Short != "nihon-go" {
		t.Errorf("manifest names = %q and %q, want the Japanese app's", manifest.Name, manifest.Short)
	}
	if len(manifest.Icons) == 0 {
		t.Error("manifest names no icons")
	}
	for _, icon := range manifest.Icons {
		get(t, "/ui/"+icon.Src, icon.Type)
	}
}
