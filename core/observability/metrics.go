// Package observability serves operational metrics on a listener of their own.
package observability

import (
	"fmt"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var bounds = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30}

type histogram struct {
	buckets [len(bounds)]uint64
	count   uint64
	sum     float64
}

// Metrics counts web requests and serves the figures in the Prometheus text format. It keeps no
// learner data.
type Metrics struct {
	inFlight  atomic.Int64
	mu        sync.Mutex
	requests  map[string]uint64
	durations map[string]histogram
}

func newMetrics() *Metrics {
	return &Metrics{requests: make(map[string]uint64), durations: make(map[string]histogram)}
}

// Begin counts a request that has started.
func (m *Metrics) Begin() { m.inFlight.Add(1) }

// End counts a finished request under its route pattern.
func (m *Metrics) End(method, pattern string, status int, elapsed time.Duration) {
	m.inFlight.Add(-1)
	switch method {
	case "GET", "HEAD", "POST", "PUT", "DELETE", "PATCH", "OPTIONS":
	default:
		method = "OTHER"
		pattern = ""
	}
	if _, path, ok := strings.Cut(pattern, " "); ok {
		pattern = path
	}
	if pattern == "" {
		pattern = "unmatched"
	}
	labels := fmt.Sprintf(`method=%q,route=%q`, method, pattern)
	counter := fmt.Sprintf(`%s,status="%d"`, labels, status)
	seconds := elapsed.Seconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.requests[counter]++
	h := m.durations[labels]
	h.count++
	h.sum += seconds
	for i, bound := range bounds {
		if seconds <= bound {
			h.buckets[i]++
		}
	}
	m.durations[labels] = h
}

func (m *Metrics) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	// why: a slow scrape must not block requests that update the counters; clone under the lock, then release it
	m.mu.Lock()
	requests, durations := maps.Clone(m.requests), maps.Clone(m.durations)
	m.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	fmt.Fprintf(w, "# HELP study_build_info Application build version.\n# TYPE study_build_info gauge\nstudy_build_info{version=%q} 1\n", BuildVersion())
	fmt.Fprintf(w, "# HELP study_http_requests_in_flight Active web requests.\n# TYPE study_http_requests_in_flight gauge\nstudy_http_requests_in_flight %d\n", m.inFlight.Load())
	fmt.Fprint(w, "# HELP study_http_requests_total Completed web requests.\n# TYPE study_http_requests_total counter\n")
	for _, labels := range slices.Sorted(maps.Keys(requests)) {
		fmt.Fprintf(w, "study_http_requests_total{%s} %d\n", labels, requests[labels])
	}
	const name = "study_http_request_duration_seconds"
	fmt.Fprint(w, "# HELP "+name+" Web request duration in seconds.\n# TYPE "+name+" histogram\n")
	for _, labels := range slices.Sorted(maps.Keys(durations)) {
		h := durations[labels]
		for i, bound := range bounds {
			fmt.Fprintf(w, name+"_bucket{%s,le=\"%g\"} %d\n", labels, bound, h.buckets[i])
		}
		fmt.Fprintf(w, name+"_bucket{%s,le=\"+Inf\"} %d\n", labels, h.count)
		fmt.Fprintf(w, name+"_sum{%s} %g\n", labels, h.sum)
		fmt.Fprintf(w, name+"_count{%s} %d\n", labels, h.count)
	}
}

// BuildVersion is the version of the program, or dev.
func BuildVersion() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
