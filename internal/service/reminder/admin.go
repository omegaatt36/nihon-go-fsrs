package reminder

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

var ErrCycleAborted = errors.New("reminder cycle aborted before completion")

type UserStatus struct {
	UserID        int64
	DueCounts     map[study.ItemKind]int
	TotalDue      int
	RemindedToday bool
}

const (
	SendReasonAlreadySent = "already_sent"
	SendReasonNothingDue  = "nothing_due"
	SendReasonFailed      = "failed"
	SendReasonDisabled    = "disabled"
	SendReasonNoChannel   = "no_channel"
)

type SendOutcome struct {
	UserID   int64
	Sent     bool
	Reason   string
	TotalDue int
}

type Admin struct {
	deps *Deps

	mu      sync.Mutex
	last    CycleResult
	hasLast bool
}

func NewAdmin(deps *Deps) *Admin {
	admin := &Admin{deps: deps}
	deps.Record = admin.Record
	return admin
}

func (a *Admin) Record(res CycleResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.last = res
	a.hasLast = true
}

func (a *Admin) LastCycle() (CycleResult, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.hasLast {
		return CycleResult{}, false
	}
	return a.last, true
}

func (a *Admin) RunOnce(ctx context.Context) (CycleResult, error) {
	res, completed, err := a.deps.RunOnce(ctx)
	if err != nil {
		return CycleResult{}, err
	}
	if !completed {
		return CycleResult{}, ErrCycleAborted
	}
	return res, nil
}

func (a *Admin) SendUser(ctx context.Context, userID int64) (SendOutcome, error) {
	now := a.deps.Now()

	result := SendOutcome{UserID: userID}
	if a.deps.Settings == nil {
		slog.Warn("reminder settings store unavailable", "user_id", userID)
		result.Reason = SendReasonFailed
		return result, nil
	}
	settings, err := a.deps.Settings.Get(ctx, userID)
	if err != nil {
		slog.Warn("read reminder settings failed", "user_id", userID, "error", err)
		result.Reason = SendReasonFailed
		return result, nil
	}
	if !settings.Enabled {
		result.Reason = SendReasonDisabled
		return result, nil
	}
	local, day, err := userLocalFrame(now, settings.Timezone)
	if err != nil {
		slog.Warn("reminder timezone unusable", "user_id", userID, "error", err)
		result.Reason = SendReasonFailed
		return result, nil
	}
	outcome := sendToUser(ctx, *a.deps, userID, settings, local, day)
	result.TotalDue = outcome.TotalDue

	switch {
	case outcome.Failed:
		result.Reason = SendReasonFailed
	case outcome.Skipped == "already_sent":
		result.Reason = SendReasonAlreadySent
	case outcome.Skipped == "nothing_due":
		result.Reason = SendReasonNothingDue
	case outcome.Skipped == "no_channel":
		result.Reason = SendReasonNoChannel
	default:
		result.Sent = true
	}
	slog.Info("admin sent single reminder", "user_id", userID, "sent", result.Sent, "reason", result.Reason)
	return result, nil
}

func (a *Admin) UserStatuses(ctx context.Context) ([]UserStatus, error) {
	users, err := a.deps.Users.KnownUsers(ctx)
	if err != nil {
		return nil, err
	}
	now := a.deps.Now()
	statuses := make([]UserStatus, 0, len(users))
	for _, id := range users {
		status := UserStatus{UserID: id, DueCounts: map[study.ItemKind]int{}}
		if settings, err := a.deps.Settings.Get(ctx, id); err != nil {
			slog.Warn("admin status settings lookup failed", "user_id", id, "error", err)
		} else if settings.Enabled {
			if _, day, err := userLocalFrame(now, settings.Timezone); err != nil {
				slog.Warn("admin status timezone unusable", "user_id", id, "error", err)
			} else if marked, err := a.deps.Dedup.ReminderSent(ctx, id, day); err != nil {
				slog.Warn("admin status dedup lookup failed", "user_id", id, "error", err)
			} else {
				status.RemindedToday = marked
			}
		}
		counts, err := a.deps.Dues.DueCounts(ctx, id, now)
		if err != nil {
			slog.Warn("admin status due counts lookup failed", "user_id", id, "error", err)
		} else if counts != nil {
			total := 0
			for kind, n := range counts {
				status.DueCounts[kind] = n
				total += n
			}
			status.TotalDue = total
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}
