// Package coordinator runs a set of servers and shuts them all down when one
// fails or the context ends.
package coordinator

import (
	"context"
	"errors"
	"fmt"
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
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	failures := make([]error, len(c.servers))
	for i, srv := range c.servers {
		wg.Go(func() {
			slog.InfoContext(runCtx, "starting server", "name", srv.Name(), "description", srv.Description())
			err := srv.Start(runCtx)
			// Not errors.Is: a joined error can hold another failure beside the
			// cancellation, and that one must be reported.
			if err == nil || err == runCtx.Err() {
				return
			}
			failures[i] = fmt.Errorf("start %s: %w", srv.Name(), err)
			cancel()
		})
	}

	<-runCtx.Done()
	// Start can still be initializing resources that Stop needs to close.
	wg.Wait()
	stopCtx, stopCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer stopCancel()
	for _, srv := range slices.Backward(c.servers) {
		slog.InfoContext(stopCtx, "stopping server", "name", srv.Name())
		if err := srv.Stop(stopCtx); err != nil {
			failures = append(failures, fmt.Errorf("stop %s: %w", srv.Name(), err))
		}
	}
	return errors.Join(failures...)
}
