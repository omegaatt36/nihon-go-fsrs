package webapp

import (
	"context"
	"log/slog"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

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

func buildAccessTokenPurgeCallback(tokens *accesstoken.Service) func(now time.Time) {
	if tokens == nil {
		return nil
	}
	return func(now time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), janitorTimeout)
		defer cancel()
		if err := tokens.Purge(ctx, now); err != nil {
			slog.Warn("access token purge failed", "error", err)
		}
	}
}

func buildOAuthPurgeCallback(service *oauth.Service) func(now time.Time) {
	if service == nil {
		return nil
	}
	return func(now time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), janitorTimeout)
		defer cancel()
		if err := service.Purge(ctx, now); err != nil {
			slog.Warn("oauth grant purge failed", "error", err)
		}
	}
}

func buildAccessPurgeCallback(service *access.Service) func(now time.Time) {
	if service == nil {
		return nil
	}
	return func(now time.Time) {
		ctx, cancel := context.WithTimeout(context.Background(), janitorTimeout)
		defer cancel()
		if err := service.Purge(ctx, now); err != nil {
			slog.Warn("join request purge failed", "error", err)
		}
	}
}

func janitorTasks(tasks ...func(now time.Time)) func(now time.Time) {
	var run []func(time.Time)
	for _, task := range tasks {
		if task != nil {
			run = append(run, task)
		}
	}
	if len(run) == 0 {
		return nil
	}
	return func(now time.Time) {
		for _, task := range run {
			task(now)
		}
	}
}
