// Package observability serves operational metrics on a separate HTTP listener.
package observability

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
)

type server struct{ http.Server }

func (s *server) Name() string        { return "Metrics" }
func (s *server) Description() string { return "Prometheus metrics on " + s.Addr }

func (s *server) Start(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.Addr)
	if err != nil {
		return fmt.Errorf("listen for metrics: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(ln) }()
	select {
	case <-ctx.Done():
		return nil
	case err := <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func (s *server) Stop(ctx context.Context) error { return s.Shutdown(ctx) }

// Register returns nil when the operator leaves the metrics address empty.
func Register(c *coordinator.Coordinator, addr string) *Metrics {
	if addr == "" {
		return nil
	}
	m := newMetrics()
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m)
	c.Register(&server{http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  time.Minute,
	}})
	return m
}
