package hosting

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/publicnet"
	"github.com/omegaatt36/nihon-go-fsrs/core/push"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/remindertext"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

func (h *Host) reminders(ctx context.Context, params *webapp.Params) (*reminder.Deps, error) {
	if !h.config.ReminderEnabled {
		return nil, nil
	}
	notifications, err := push.New(ctx, h.Store, h.config.pushContact(), publicnet.NewClient(10*time.Second))
	if err != nil {
		return nil, fmt.Errorf("set up browser notifications: %w", err)
	}
	locale := h.ReminderLocale
	if locale == "" && len(params.Language.LearnerLanguages) > 0 {
		locale = params.Language.LearnerLanguages[0]
	}
	settings := sqlite.ReminderSettingsStore{Store: h.Store}
	deps := &reminder.Deps{
		Users:    reminder.NewAllowedUsers(h.Store, params.Access),
		Writer:   remindertext.Writer{Streak: params.Scheduler, Preferences: h.Store, DefaultLocale: locale},
		Dedup:    h.Store,
		Settings: settings,
		Telegram: h.Telegram,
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
