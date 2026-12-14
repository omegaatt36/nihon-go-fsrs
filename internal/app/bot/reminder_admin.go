package telegrambot

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// ErrCycleAborted reports that a manual reminder cycle stopped before
// finishing every user (for example a shutting-down process).
var ErrCycleAborted = errors.New("reminder cycle aborted before completion")

// ReminderAdmin adapts the shared reminder cycle to the webapp admin page's
// interfaces. It cannot live in webapp (bot already imports webapp), and it
// must not duplicate cycle logic, so it only translates types.
type ReminderAdmin struct {
	deps *ReminderDeps

	mu      sync.Mutex
	last    CycleResult
	hasLast bool
}

// NewReminderAdmin builds the adapter over an already-wired ReminderDeps so
// manual triggers run the same code as the scheduled loop. It installs itself
// as deps.Record right here, so every cycle — scheduled or manual — records
// exactly once through the same hook, independent of statement order elsewhere.
func NewReminderAdmin(deps *ReminderDeps) *ReminderAdmin {
	admin := &ReminderAdmin{deps: deps}
	deps.Record = admin.Record
	return admin
}

// Record stores the result of any completed cycle for the status page; wire it
// into deps.Record so scheduled cycles show up too.
func (a *ReminderAdmin) Record(res CycleResult) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.last = res
	a.hasLast = true
}

// LastCycle returns the most recent completed cycle's summary, if any.
func (a *ReminderAdmin) LastCycle() (webapp.AdminCycleResult, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.hasLast {
		return webapp.AdminCycleResult{}, false
	}
	return adminResult(a.last), true
}

// AdminRunOnce executes one full reminder cycle now, with identical semantics
// to the scheduled path, and returns its counters.
func (a *ReminderAdmin) AdminRunOnce(ctx context.Context) (webapp.AdminCycleResult, error) {
	res, completed, err := a.deps.RunOnce(ctx)
	if err != nil {
		return webapp.AdminCycleResult{}, err
	}
	if !completed {
		return webapp.AdminCycleResult{}, ErrCycleAborted
	}
	return adminResult(res), nil
}

// AdminSendUser reminds one specific user now, with the same dedup and
// silence rules as a cycle (minus the cycle bookkeeping — it never touches
// LastCycle). The outcome explains a skip so the admin page can say why
// nothing arrived.
func (a *ReminderAdmin) AdminSendUser(ctx context.Context, userID int64) (webapp.AdminSendOutcome, error) {
	now := a.deps.Now()

	result := webapp.AdminSendOutcome{UserID: userID}
	// Same settings gate as the scheduled loop: a user who has not opted in
	// receives nothing, even from an explicit admin trigger. A nil
	// settings store degrades this send like a lookup failure instead of
	// panicking.
	if a.deps.Settings == nil {
		slog.Warn("reminder settings store unavailable", "user_id", userID)
		result.Reason = webapp.SendReasonFailed
		return result, nil
	}
	settings, err := a.deps.Settings.Get(ctx, userID)
	if err != nil {
		slog.Warn("read reminder settings failed", "user_id", userID, "error", err)
		result.Reason = webapp.SendReasonFailed
		return result, nil
	}
	if !settings.Enabled {
		result.Reason = webapp.SendReasonDisabled
		return result, nil
	}
	local, day, err := userLocalFrame(now, settings.Timezone)
	if err != nil {
		slog.Warn("reminder timezone unusable", "user_id", userID, "error", err)
		result.Reason = webapp.SendReasonFailed
		return result, nil
	}
	outcome := sendToUser(ctx, *a.deps, userID, local, day)
	result.TotalDue = outcome.TotalDue

	switch {
	case outcome.Failed:
		result.Reason = webapp.SendReasonFailed
	case outcome.Skipped == "already_sent":
		result.Reason = webapp.SendReasonAlreadySent
	case outcome.Skipped == "nothing_due":
		result.Reason = webapp.SendReasonNothingDue
	default:
		result.Sent = true
	}
	slog.Info("admin sent single reminder", "user_id", userID, "sent", result.Sent, "reason", result.Reason)
	return result, nil
}

// AdminUserStatuses assembles one read-only row per known user: due counts per
// drill kind and today's dedup state. Per-user failures degrade that row
// instead of failing the whole page.
func (a *ReminderAdmin) AdminUserStatuses(ctx context.Context) ([]webapp.AdminUserStatus, error) {
	users, err := a.deps.Users.KnownUsers(ctx)
	if err != nil {
		return nil, err
	}
	now := a.deps.Now()
	statuses := make([]webapp.AdminUserStatus, 0, len(users))
	for _, id := range users {
		status := webapp.AdminUserStatus{UserID: id, DueCounts: map[domain.ItemKind]int{}}
		// RemindedToday keys off the user's own local calendar day, exactly
		// like the scheduled loop's dedup; a settings read failure just
		// degrades the flag instead of the whole page.
		if settings, err := a.deps.Settings.Get(ctx, id); err != nil {
			slog.Warn("admin status settings lookup failed", "user_id", id, "error", err)
		} else if settings.Enabled {
			if _, day, err := userLocalFrame(now, settings.Timezone); err != nil {
				slog.Warn("admin status timezone unusable", "user_id", id, "error", err)
			} else if marked, err := a.deps.Dedup.Marked(ctx, id, day); err != nil {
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

func adminResult(res CycleResult) webapp.AdminCycleResult {
	return webapp.AdminCycleResult{
		At:              res.At,
		Scanned:         res.Scanned,
		Sent:            res.Sent,
		Failed:          res.Failed,
		SkippedDedup:    res.SkippedDedup,
		SkippedSilent:   res.SkippedSilent,
		SkippedOptedOut: res.SkippedOptedOut,
		SkippedWaiting:  res.SkippedWaiting,
		SkippedErrored:  res.SkippedErrored,
	}
}
