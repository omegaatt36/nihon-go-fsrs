package webapp

import (
	"context"
	"log/slog"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// buildGuestPurgeCallback purges guest progress rows older than guestSessionMaxAge.
// It returns nil outside guest mode, so the janitor never touches the progress table.
func buildGuestPurgeCallback(scheduler *practice.Scheduler, allowGuest bool) func(now time.Time) {
	if !allowGuest || scheduler == nil {
		return nil
	}
	return func(now time.Time) {
		if err := scheduler.PurgeGuestProgress(context.Background(), now.Add(-guestSessionMaxAge)); err != nil {
			slog.Warn("guest progress purge failed", "error", err)
		}
	}
}
