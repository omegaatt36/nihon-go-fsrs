package coordinator

import "context"

// Server defines the interface for an inbound server that can be managed by a
// coordinator. The Mini App HTTP server and the Telegram bot both implement it.
type Server interface {
	// Start must return on cancellation without waiting for Stop.
	// Stop runs after all Start calls return, including failed starts.
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Name() string
	Description() string
}
