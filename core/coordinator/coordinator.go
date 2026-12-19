// Package coordinator runs a set of servers and shuts them all down when one
// fails or the context ends.
package coordinator

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"time"
)

type Coordinator struct {
	servers []Server
}

func New() *Coordinator {
	return &Coordinator{}
}

func (c *Coordinator) Register(server Server) {
	c.servers = append(c.servers, server)
}

// Run starts every registered server concurrently and blocks until the
// context is cancelled or a server fails, then stops servers in reverse order.
func (c *Coordinator) Run(ctx context.Context) error {
	var wg sync.WaitGroup
	errChan := make(chan error, len(c.servers))

	for _, srv := range c.servers {
		wg.Go(func() {
			slog.Info("starting server", "name", srv.Name(), "description", srv.Description())
			if err := srv.Start(ctx); err != nil {
				slog.Error("server failed", "name", srv.Name(), "error", err)
				errChan <- err
			}
		})
	}

	select {
	case <-ctx.Done():
		slog.Info("shutdown signal received, initiating graceful shutdown...")
	case err := <-errChan:
		slog.Error("shutting down due to server error", "error", err)
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopCancel()

	for _, srv := range slices.Backward(c.servers) {

		slog.Info("stopping server", "name", srv.Name())
		if err := srv.Stop(stopCtx); err != nil {
			slog.Error("failed to stop server", "name", srv.Name(), "error", err)
		}
	}

	wg.Wait()
	slog.Info("all servers stopped")
	return nil
}
