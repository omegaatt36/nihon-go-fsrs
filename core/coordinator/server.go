package coordinator

import "context"

type Server interface {
	// Start returns when ctx is cancelled, without waiting for Stop.
	Start(ctx context.Context) error
	// Stop runs after every Start has returned, also after a Start that failed.
	Stop(ctx context.Context) error
	Name() string
	Description() string
}
