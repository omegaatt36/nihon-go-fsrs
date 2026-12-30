package reminder

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const reminderScanInterval = time.Minute

type DueCounter interface {
	DueCounts(ctx context.Context, userID int64, now time.Time) (map[study.ItemKind]int, error)
}

type WeekStreaker interface {
	WeekStreak(ctx context.Context, userID int64, now time.Time) (study.WeekStreak, error)
}

type Sender interface {
	SendReminder(ctx context.Context, userID int64, text, button string) error
}

var (
	ErrNoDevice    = errors.New("reminder: no device to send to")
	ErrUnreachable = errors.New("reminder: learner cannot be reached")
)

type Dedup interface {
	MarkReminderSent(ctx context.Context, userID int64, day time.Time) error
	ReminderSent(ctx context.Context, userID int64, day time.Time) (bool, error)
}

type Deps struct {
	Users         UserLister
	Dues          DueCounter
	Streak        WeekStreaker
	Dedup         Dedup
	Settings      learner.ReminderSettingsStore
	Telegram      Sender
	Browser       Sender
	Preferences   learner.PreferencesStore
	DefaultLocale string
	Now           func() time.Time
	Record        func(CycleResult)
}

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
	prefs := readPrefs(ctx, deps.Preferences, id)
	counts = maps.Clone(counts)
	for kind := range counts {
		if kind != domain.ItemShadow && !prefs.reviews(kind) {
			delete(counts, kind)
		}
	}
	total := 0
	for _, n := range counts {
		total += n
	}
	drills, shadow := domain.DrillDue(counts), counts[domain.ItemShadow]
	if drills == 0 && shadow == 0 {
		return userOutcome{Skipped: "nothing_due"}
	}
	var week study.WeekStreak
	if deps.Streak != nil {
		if week, err = deps.Streak.WeekStreak(ctx, id, now); err != nil {
			slog.Warn("reminder week streak read failed; sending without it", "user_id", id, "error", err)
			week = study.WeekStreak{}
		}
	}
	text := textFor(prefs.Locale, deps.DefaultLocale)
	message := reminderMessage(text, drills, shadow, day, week, now)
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

func deliver(ctx context.Context, deps Deps, id int64, settings learner.ReminderSettings, message, button string) delivery {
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

func reminderMessage(text messages, drills, shadow int, day time.Time, week study.WeekStreak, now time.Time) string {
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
	case days >= study.ActiveDaysPerWeek && week.Weeks >= 2:
		weekLine = fmt.Sprintf(text.WeekRun, days, week.Weeks)
	case days >= study.ActiveDaysPerWeek:
		weekLine = fmt.Sprintf(text.WeekReached, days)
	case days == study.ActiveDaysPerWeek-1 && study.DaysIntoWeek(now) < 6:
		weekLine = text.WeekOneMore
	default:
		weekLine = fmt.Sprintf(text.WeekSoFar, days)
	}
	if weekLine == "" {
		return line
	}
	return line + "\n" + weekLine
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
