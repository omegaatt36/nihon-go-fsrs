package webapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
)

func TestMetricsUsePatternsAndRecoveredStatus(t *testing.T) {
	metrics := observability.Register(coordinator.New(), "127.0.0.1:0")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /course/{id}", func(http.ResponseWriter, *http.Request) { panic("synthetic failure") })
	mux.HandleFunc("GET /empty", func(http.ResponseWriter, *http.Request) {})
	handler := requestLogging(recoverPanics(mux), sessionCookieName, metrics)
	for _, path := range []string{"/course/private-id?token=secret", "/empty", "/metrics", "/ui/health"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if path == "/metrics" && rec.Code != http.StatusNotFound {
			t.Fatalf("public metrics status %d", rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	metrics.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	got := rec.Body.String()
	for _, deny := range []string{"private-id", "secret", "/ui/health", "/metrics", "synthetic failure"} {
		if strings.Contains(got, deny) {
			t.Errorf("metrics include %q", deny)
		}
	}
	for _, want := range []string{
		`route="/course/{id}",status="500"} 1`,
		`route="/empty",status="200"} 1`,
		`route="unmatched",status="404"} 1`,
		"study_http_requests_in_flight 0",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("metrics missing %q", want)
		}
	}
}
