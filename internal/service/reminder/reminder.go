// Package reminder tells learners once a day, at the time they chose, what is
// due for review.
package reminder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// reminderScanInterval is how often the reminder loop wakes to scan every
// user's settings. Each user fires at most once per their own local calendar
// day, so a one-minute scan granularity is far finer than needed.
const reminderScanInterval = time.Minute

// DueCounter reports, per drill kind, how many items are due for a user at
// the given moment.
type DueCounter interface {
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
}

// WeekStreaker counts a learner's practice by week, as Home shows it.
type WeekStreaker interface {
	WeekStreak(ctx context.Context, userID int64, now time.Time) (domain.WeekStreak, error)
}

// Sender delivers one reminder to a learner, with a button labeled button that
// opens the app.
type Sender interface {
	SendReminder(ctx context.Context, userID int64, text, button string) error
}

var (
	// ErrNoDevice means the learner set nothing up on a channel, so there was
	// nothing to try.
	ErrNoDevice = errors.New("reminder: no device to send to")
	// ErrUnreachable means a channel cannot reach the learner and trying again
	// will not help, such as a bot they blocked.
	ErrUnreachable = errors.New("reminder: learner cannot be reached")
)

// Dedup records, per learner and local calendar date, whether a reminder was
// already sent, so that it never fires twice on the same day.
type Dedup interface {
	// MarkReminderSent persists that a reminder reached userID on day.
	MarkReminderSent(ctx context.Context, userID int64, day time.Time) error
	// ReminderSent reports whether a reminder already reached userID on day.
	ReminderSent(ctx context.Context, userID int64, day time.Time) (bool, error)
}

// Deps carries the collaborators the reminder loop needs.
type Deps struct {
	Users UserLister
	Dues  DueCounter
	// Disabled lists drills this server cannot serve, such as particles after
	// their data pack was removed. Their due rows stay out of the reminder,
	// matching the home page, which shows no card for them.
	Disabled []study.ItemKind
	// Streak, when set, adds the week's practice days to the message.
	Streak WeekStreaker
	Dedup  Dedup
	// Settings must be non-nil: it decides whether each user receives
	// reminders at all — a user without an enabled settings row is never
	// messaged. A nil store is a programming error and runCycle
	// reports it instead of guessing a default.
	Settings domain.ReminderSettingsStore
	// Telegram and Browser are the channels this server has; nil leaves one
	// out. A learner gets the reminder on every one they turned on.
	Telegram Sender
	Browser  Sender
	// Preferences, when set, supplies the language each learner picked in the
	// app; learners on automatic get DefaultLocale (English when empty).
	Preferences   domain.LearnerPreferencesStore
	DefaultLocale string
	// Now returns server-local wall-clock time; tests substitute a fixed clock.
	Now func() time.Time
	// Record, when set, observes every completed cycle regardless of whether it
	// was scheduled or admin-triggered (used by the admin status page).
	Record func(CycleResult)
}

// CycleResult counts one completed reminder cycle's outcomes per user. The
// counters partition Scanned, so the arithmetic sent+failed+skipped_* always
// reconciles.
type CycleResult struct {
	At time.Time
	// Scanned is the number of known users considered this cycle.
	Scanned int
	Sent    int
	Failed  int
	// SkippedDedup, SkippedSilent and SkippedOptedOut count users the cycle
	// deliberately left alone: already reminded today, nothing due, or
	// reminders turned off or on for no channel.
	SkippedDedup    int
	SkippedSilent   int
	SkippedOptedOut int
	// SkippedWaiting counts enabled users whose local fire minute has not
	// arrived yet; the next scan retries them.
	SkippedWaiting int
	// SkippedErrored counts users skipped because their settings could not be
	// read — quiet under a sustained DB fault unless surfaced.
	SkippedErrored int
}

// Server runs the reminder loop beside the app's other servers.
type Server struct{ deps *Deps }

// NewServer shares deps with the admin page, so both send the same way.
func NewServer(deps *Deps) *Server { return &Server{deps: deps} }

// Start blocks until ctx is cancelled.
func (s *Server) Start(ctx context.Context) error {
	Run(ctx, *s.deps)
	return nil
}

// Stop has nothing to release: cancelling Start's context ends the loop.
func (s *Server) Stop(context.Context) error { return nil }

// Name identifies the server in logs.
func (s *Server) Name() string { return "Reminders" }

// Description says what the server does.
func (s *Server) Description() string { return "Reminds learners once a day of what is due" }

// Run drives the reminder loop until ctx is cancelled: every
// reminderScanInterval it scans all known users and fires each enabled
// user's reminder once their local time of day has reached their configured
// minute, at most once per their local calendar day.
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

// userLocalFrame converts a server-side instant into the user's local frame for
// the IANA zone name. day is midnight of local's calendar date, the dedup key
// for the user's local day. A zone that no longer resolves is an error the
// caller treats like any other unreadable setting.
func userLocalFrame(now time.Time, timezone string) (local, day time.Time, err error) {
	loc, err := domain.ParseTimezone(timezone)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	local = now.In(loc)
	day = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	return local, day, nil
}

// userOutcome is the per-user verdict of one reminder attempt, shared by the
// cycle loop and the admin's single-user send.
type userOutcome struct {
	Sent     bool
	Skipped  string // "already_sent", "nothing_due", "no_channel", or "" when sent/failed
	Failed   bool
	TotalDue int
}

// sendToUser runs the dedup → due-count → send → mark-sent sequence for one
// user. now and day must already be in the user's local frame (see
// userLocalFrame). Failures degrade to a Failed outcome instead of an error,
// mirroring the cycle's per-user error isolation.
func sendToUser(ctx context.Context, deps Deps, id int64, settings domain.ReminderSettings, now, day time.Time) userOutcome {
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
	prefs := readPrefs(ctx, deps.Preferences, id)
	counts = maps.Clone(counts)
	for _, kind := range deps.Disabled {
		delete(counts, kind)
	}
	// The review count must match Home's, which counts only the drills the
	// learner reviews and leaves shadow cards to the reader; a shadow-only day
	// gets its own message.
	if prefs.Reviews != nil {
		for kind := range counts {
			if kind != domain.ItemShadow && !prefs.Reviews[kind] {
				delete(counts, kind)
			}
		}
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	drills, shadow := domain.DrillDue(counts), counts[domain.ItemShadow]
	if drills == 0 && shadow == 0 {
		return userOutcome{Skipped: "nothing_due"} // nothing due today stays silent
	}
	var week domain.WeekStreak
	if deps.Streak != nil {
		// Home counts weeks in server-local time, as activity days are stored.
		if week, err = deps.Streak.WeekStreak(ctx, id, deps.Now()); err != nil {
			slog.Warn("reminder week streak read failed; sending without it", "user_id", id, "error", err)
			week = domain.WeekStreak{}
		}
	}
	text := textFor(prefs.Locale, deps.DefaultLocale)
	message := reminderMessage(text, drills, shadow, day, week, deps.Now())
	outcome := userOutcome{TotalDue: total}
	switch deliver(ctx, deps, id, settings, message, text.OpenButton) {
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
	// A failure worth trying again must not claim the day.
	if err := deps.Dedup.MarkReminderSent(ctx, id, day); err != nil {
		slog.Error("mark reminder sent failed", "user_id", id, "day", day.Format("2006-01-02"), "error", err)
	}
	return outcome
}

// delivery is how sending one reminder over every channel went.
type delivery int

const (
	notTried  delivery = iota // the learner has no channel
	tryAgain                  // a later scan may succeed
	giveUp                    // no channel will reach them today
	delivered                 // at least one channel got through
)

// deliver sends message over each channel the learner turned on. One that gets
// through is enough: trying the others again would remind the learner twice.
func deliver(ctx context.Context, deps Deps, id int64, settings domain.ReminderSettings, message, button string) delivery {
	channels := map[string]Sender{}
	if deps.Telegram != nil && settings.Telegram {
		channels["telegram"] = deps.Telegram
	}
	if deps.Browser != nil {
		channels["browser"] = deps.Browser
	}
	result := notTried
	for name, channel := range channels {
		err := channel.SendReminder(ctx, id, message, button)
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

// reminderMessage words one reminder: a line picked by day for the due
// drills, or for due shadowing when no drill is due, then how this week's
// practice stands. A week with no practice yet says nothing about it.
func reminderMessage(text messages, drills, shadow int, day time.Time, week domain.WeekStreak, now time.Time) string {
	pick := day.YearDay()
	var line string
	if drills > 0 {
		line = fmt.Sprintf(text.Reminder[pick%len(text.Reminder)], drills)
	} else {
		line = fmt.Sprintf(text.ShadowReminder[pick%len(text.ShadowReminder)], shadow)
	}
	var weekLine string
	switch days := week.DaysThisWeek; {
	case days == 0:
	case days >= domain.ActiveDaysPerWeek && week.Weeks >= 2:
		weekLine = fmt.Sprintf(text.WeekRun, days, week.Weeks)
	case days >= domain.ActiveDaysPerWeek:
		weekLine = fmt.Sprintf(text.WeekReached, days)
	case days == domain.ActiveDaysPerWeek-1 && domain.DaysIntoWeek(now) < 6:
		weekLine = text.WeekOneMore
	default:
		weekLine = fmt.Sprintf(text.WeekSoFar, days)
	}
	if weekLine == "" {
		return line
	}
	return line + "\n" + weekLine
}

// runCycle performs one reminder scan against every known user at the given
// server-side moment, isolating failures per user so one learner's breakage
// cannot stop anyone else's reminder. Each user is judged in their own frame:
// disabled settings (or a failed settings read) skip them entirely, otherwise
// their local time of day must have reached their configured minute and their
// local calendar day must not already carry a sent mark.
// It is the single code path shared by the scheduled loop and the admin
// trigger, so both carry identical dedup and error semantics. completed is
// false when the cycle aborted before finishing.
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
			res.SkippedOptedOut++ // counted apart from dedup/silent skips
			continue
		}
		local, day, err := userLocalFrame(now, settings.Timezone)
		if err != nil {
			slog.Warn("reminder timezone unusable; skipping user", "user_id", id, "error", err)
			res.SkippedErrored++
			continue
		}
		if local.Hour()*60+local.Minute() < settings.MinuteOfDay {
			res.SkippedWaiting++ // not yet the user's local reminder time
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

// runOnce keeps the loop-facing signature of one cycle: just its cycle-level error.
func runOnce(ctx context.Context, deps Deps, now time.Time) error {
	_, _, err := runCycle(ctx, deps, now)
	return err
}

// RunOnce executes one reminder scan right now with exactly the scheduled
// semantics. completed is false when the scan was aborted mid-way (for
// example by context cancellation); partial counters are still returned.
func (d Deps) RunOnce(ctx context.Context) (CycleResult, bool, error) {
	return runCycle(ctx, d, d.Now())
}

// logSummary emits one structured record per completed reminder cycle for
// post-hoc diagnosis.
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
