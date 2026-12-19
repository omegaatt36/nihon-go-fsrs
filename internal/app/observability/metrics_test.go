package observability

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
)

func scrape(m *Metrics) string {
	rec := httptest.NewRecorder()
	m.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	return rec.Body.String()
}

func TestScrape(t *testing.T) {
	m := newMetrics()
	m.Begin()
	if !strings.Contains(scrape(m), "study_http_requests_in_flight 1") {
		t.Fatal("missing in-flight request")
	}
	m.End("GET", "GET /item/{id}", 200, 20*time.Millisecond)
	m.Begin()
	m.End("SENSITIVE", "", 404, time.Second)
	got := scrape(m)
	for _, want := range []string{
		"study_build_info{version=",
		"study_http_requests_in_flight 0",
		`study_http_requests_total{method="GET",route="/item/{id}",status="200"} 1`,
		`study_http_requests_total{method="OTHER",route="unmatched",status="404"} 1`,
		`study_http_request_duration_seconds_bucket{method="GET",route="/item/{id}",le="+Inf"} 1`,
		`study_http_request_duration_seconds_count{method="GET",route="/item/{id}"} 1`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "SENSITIVE") || strings.Contains(scrape(newMetrics()), "/item/") {
		t.Fatal("unbounded label or shared registry")
	}
}

func TestListenerLifecycle(t *testing.T) {
	c := coordinator.New()
	if Register(c, "") != nil {
		t.Fatal("empty address enabled metrics")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	Register(c, ln.Addr().String())
	if err := c.Run(t.Context()); err == nil {
		t.Fatal("bind failure was lost")
	}
	c = coordinator.New()
	Register(c, "127.0.0.1:0")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Run(ctx); err != nil {
		t.Fatal(err)
	}
}
