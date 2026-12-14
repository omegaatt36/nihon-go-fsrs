package webapp

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Check the shipped output rather than trusting a successful frontend compilation.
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
