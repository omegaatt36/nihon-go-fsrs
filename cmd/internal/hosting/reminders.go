package hosting

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/publicnet"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/push"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/remindertext"
)

func (c *Config) ReminderFlag() cli.Flag {
	return &cli.BoolFlag{
		Name:        "reminder-enabled",
		Sources:     cli.EnvVars("REMINDER_ENABLED"),
		Destination: &c.ReminderEnabled,
		Usage:       "enable daily reminders, as browser notifications and over the Telegram bot if there is one; per-user opt-in settings govern who receives reminders (off by default)",
	}
}

func (c *Config) Reminders(ctx context.Context, store *sqlite.Store, params *webapp.Params, locale string) (*reminder.Deps, error) {
	if !c.ReminderEnabled {
		return nil, nil
	}
	notifications, err := push.New(ctx, store, c.pushContact(), publicnet.NewClient(10*time.Second))
	if err != nil {
		return nil, fmt.Errorf("set up browser notifications: %w", err)
	}
	settings := sqlite.ReminderSettingsStore{Store: store}
	deps := &reminder.Deps{
		Users:    reminder.NewAllowedUsers(store, params.Access),
		Writer:   remindertext.Writer{Streak: params.Scheduler, Preferences: store, DefaultLocale: locale},
		Dedup:    store,
		Settings: settings,
		Browser:  notifications,
		Now:      time.Now,
	}
	params.ReminderSettings, params.Push = settings, notifications
	if params.AdminUserID != 0 {
		admin := reminder.NewAdmin(deps)
		params.AdminReminderStatus, params.AdminReminderTrigger = admin, admin
	}
	return deps, nil
}

func (c *Config) pushContact() string {
	if u, err := url.Parse(c.PublicURL); err == nil && u.Scheme == "https" {
		return c.PublicURL
	}
	return "https://github.com/omegaatt36/nihon-go-fsrs"
}
