package webapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRenderError(t *testing.T) {
	rec := httptest.NewRecorder()
	renderError(rec, httptest.NewRequest(http.MethodGet, "/ui/api/quiz", nil), http.StatusNotImplemented, "<verb quiz not configured>")
	if rec.Code != http.StatusNotImplemented {
		t.Errorf("status = %d, want 501", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if got := decodeEnvelopeError(t, rec); got != "<verb quiz not configured>" {
		t.Errorf("error = %q", got)
	}
}
