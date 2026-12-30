// Package reminder reminds learners once a day, at the time they chose, of what is due.
package reminder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

const reminderScanInterval = time.Minute

type DueCounter interface {
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
}

// Message is one reminder. Due is how many items it tells the learner about.
type Message struct {
	Text   string
	Button string
	Due    int
}

// Writer words the reminder from what is due. Now is in the learner's time zone. It returns
// false when there is nothing to remind the learner of.
type Writer interface {
	WriteReminder(ctx context.Context, userID int64, due map[study.ItemKind]int, now time.Time) (Message, bool)
}

// Sender delivers a reminder. It returns ErrNoDevice when the learner has not set it up, and
// ErrUnreachable when trying again today cannot help.
type Sender interface {
	SendReminder(ctx context.Context, userID int64, text, button string) error
}

var (
	ErrNoDevice    = errors.New("reminder: no device to send to")
	ErrUnreachable = errors.New("reminder: learner cannot be reached")
)

// Dedup remembers who was reminded on which day, also across restarts.
type Dedup interface {
	MarkReminderSent(ctx context.Context, userID int64, day time.Time) error
	ReminderSent(ctx context.Context, userID int64, day time.Time) (bool, error)
}

// Deps is what the reminders need. Telegram and Browser may be nil.
type Deps struct {
	Users    UserLister
	Dues     DueCounter
	Writer   Writer
	Dedup    Dedup
	Settings learner.ReminderSettingsStore
	Telegram Sender
	Browser  Sender
	Now      func() time.Time
	Record   func(CycleResult)
}

// CycleResult counts what one pass over the learners did.
type CycleResult struct {
	At              time.Time
	Scanned         int
	Sent            int
	Failed          int
	SkippedDedup    int
	SkippedSilent   int
	SkippedOptedOut int
	SkippedWaiting  int
	SkippedErrored  int
}

type Server struct{ deps *Deps }

func NewServer(deps *Deps) *Server { return &Server{deps: deps} }

func (s *Server) Start(ctx context.Context) error {
	Run(ctx, *s.deps)
	return nil
}

func (s *Server) Stop(context.Context) error { return nil }

func (s *Server) Name() string { return "Reminders" }

func (s *Server) Description() string { return "Reminds learners once a day of what is due" }

func Run(ctx context.Context, deps Deps) {
	ticker := time.NewTicker(reminderScanInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if err := runOnce(ctx, deps, deps.Now()); err != nil {
			slog.Error("reminder scan failed", "error", err)
		}
	}
}

func userLocalFrame(now time.Time, timezone string) (local, day time.Time, err error) {
	loc, err := study.ParseTimezone(timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	local = now.In(loc)
	day = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	return local, day, nil
}

type userOutcome struct {
	Sent     bool
	Skipped  string
	Failed   bool
	TotalDue int
}

func sendToUser(ctx context.Context, deps Deps, id int64, settings learner.ReminderSettings, now, day time.Time) userOutcome {
	marked, err := deps.Dedup.ReminderSent(ctx, id, day)
	if err != nil {
		slog.Warn("reminder dedup read failed; treating user as already sent", "user_id", id, "error", err)
		return userOutcome{Failed: true}
	}
	if marked {
		return userOutcome{Skipped: "already_sent"}
	}
	counts, err := deps.Dues.DueCounts(ctx, id, now)
	if err != nil {
		slog.Warn("query due counts failed", "user_id", id, "error", err)
		return userOutcome{Failed: true}
	}
	message, ok := deps.Writer.WriteReminder(ctx, id, counts, now)
	if !ok {
		return userOutcome{Skipped: "nothing_due"}
	}
	outcome := userOutcome{TotalDue: message.Due}
	switch deliver(ctx, deps, id, settings, message) {
	case notTried:
		outcome.Skipped = "no_channel"
		return outcome
	case tryAgain:
		outcome.Failed = true
		return outcome
	case giveUp:
		outcome.Failed = true
	case delivered:
		outcome.Sent = true
	}
	if err := deps.Dedup.MarkReminderSent(ctx, id, day); err != nil {
		slog.Error("mark reminder sent failed", "user_id", id, "day", day.Format("2006-01-02"), "error", err)
	}
	return outcome
}

type delivery int

const (
	notTried delivery = iota
	tryAgain
	giveUp
	delivered
)

func deliver(ctx context.Context, deps Deps, id int64, settings learner.ReminderSettings, message Message) delivery {
	channels := map[string]Sender{}
	if deps.Telegram != nil && settings.Telegram {
		channels["telegram"] = deps.Telegram
	}
	if deps.Browser != nil {
		channels["browser"] = deps.Browser
	}
	result := notTried
	for name, channel := range channels {
		err := channel.SendReminder(ctx, id, message.Text, message.Button)
		switch {
		case err == nil:
			result = delivered
		case errors.Is(err, ErrNoDevice):
		case errors.Is(err, ErrUnreachable):
			slog.Warn("learner cannot be reached", "user_id", id, "channel", name, "error", err)
			if result == notTried {
				result = giveUp
			}
		default:
			slog.Warn("send reminder failed", "user_id", id, "channel", name, "error", err)
			if result != delivered {
				result = tryAgain
			}
		}
	}
	return result
}

func runCycle(ctx context.Context, deps Deps, now time.Time) (res CycleResult, completed bool, err error) {
	if deps.Settings == nil {
		return res, false, fmt.Errorf("reminder settings store is required (nil Deps.Settings)")
	}
	users, err := deps.Users.KnownUsers(ctx)
	if err != nil {
		return res, false, fmt.Errorf("list known users: %w", err)
	}
	res.At = now
	res.Scanned = len(users)
	for _, id := range users {
		if ctx.Err() != nil {
			slog.Warn("daily reminder cycle aborted",
				"scanned", res.Scanned,
				"sent", res.Sent,
				"failed", res.Failed,
				"skipped_dedup", res.SkippedDedup,
				"skipped_silent", res.SkippedSilent,
				"skipped_opted_out", res.SkippedOptedOut,
				"skipped_waiting", res.SkippedWaiting,
				"skipped_errored", res.SkippedErrored,
				"cycle_at", now.Format(time.RFC3339),
			)
			return res, false, nil
		}
		settings, err := deps.Settings.Get(ctx, id)
		if err != nil {
			slog.Warn("read reminder settings failed; skipping user", "user_id", id, "error", err)
			res.SkippedErrored++
			continue
		}
		if !settings.Enabled {
			res.SkippedOptedOut++
			continue
		}
		local, day, err := userLocalFrame(now, settings.Timezone)
		if err != nil {
			slog.Warn("reminder timezone unusable; skipping user", "user_id", id, "error", err)
			res.SkippedErrored++
			continue
		}
		if local.Hour()*60+local.Minute() < settings.MinuteOfDay {
			res.SkippedWaiting++
			continue
		}
		outcome := sendToUser(ctx, deps, id, settings, local, day)
		switch {
		case outcome.Failed:
			res.Failed++
		case outcome.Skipped == "already_sent":
			res.SkippedDedup++
		case outcome.Skipped == "nothing_due":
			res.SkippedSilent++
		case outcome.Skipped == "no_channel":
			res.SkippedOptedOut++
		default:
			res.Sent++
		}
	}
	logSummary(res)
	if deps.Record != nil {
		deps.Record(res)
	}
	return res, true, nil
}

func runOnce(ctx context.Context, deps Deps, now time.Time) error {
	_, _, err := runCycle(ctx, deps, now)
	return err
}

func (d Deps) RunOnce(ctx context.Context) (CycleResult, bool, error) {
	return runCycle(ctx, d, d.Now())
}

func logSummary(res CycleResult) {
	slog.Info("daily reminder summary",
		"scanned", res.Scanned,
		"sent", res.Sent,
		"failed", res.Failed,
		"skipped_dedup", res.SkippedDedup,
		"skipped_silent", res.SkippedSilent,
		"skipped_opted_out", res.SkippedOptedOut,
		"skipped_waiting", res.SkippedWaiting,
		"skipped_errored", res.SkippedErrored,
		"cycle_at", res.At.Format(time.RFC3339),
	)
}
