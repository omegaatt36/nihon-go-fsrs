package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/server"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/publicnet"
	telegrambot "github.com/omegaatt36/nihon-go-fsrs/internal/app/bot"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/push"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reminder"
)

var (
	config          server.Config
	webAppURL       string
	adminUserID     string
	verbose         bool
	botLocale       string
	reminderEnabled bool
	joinRequests    bool
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	setup, err := config.Setup(ctx)
	if err != nil {
		return err
	}
	store, params := setup.Store, setup.Params
	defer store.Close()

	coord := coordinator.New()
	if config.BotToken != "" && webAppURL == "" {
		return fmt.Errorf("WEB_APP_URL is required when BOT_TOKEN is set")
	}
	loginCodes := otp.NewStore(store)
	// An absent, empty, or malformed admin ID keeps the feature off; no error so a
	// mis-typed env var never blocks an otherwise working deployment.
	adminID, adminEnabled := webapp.ParseAdminUserID(adminUserID)
	if !adminEnabled && strings.TrimSpace(adminUserID) != "" {
		slog.Warn("ignoring invalid ADMIN_USER_ID — admin endpoints stay disabled", "raw", adminUserID)
	}
	accounts, err := access.New(access.Options{Allowlist: params.Allowlist, Store: store, AdminID: adminID, Requests: joinRequests})
	if err != nil {
		return err
	}
	if joinRequests && len(params.Proxies.Trusted) == 0 && !params.Proxies.TrustLast {
		slog.Warn("join requests are on without TRUSTED_PROXIES: behind a reverse proxy every visitor shares one rate limit and the security log names the proxy")
	}
	courseOwner := config.CoursesUserID
	if courseOwner == 0 {
		courseOwner = adminID
	}
	courseimport.AtStartup(ctx, store, params.Catalog, courseOwner, config.CoursesDir)
	settings := sqlite.ReminderSettingsStore{Store: store}
	bot := telegrambot.NewServer(telegrambot.Config{
		BotToken:      config.BotToken,
		WebAppURL:     webAppURL,
		OTP:           loginCodes,
		Access:        accounts,
		Verbose:       verbose,
		DefaultLocale: botLocale,
	})
	var reminders *reminder.Deps
	var notifications *push.Service
	if reminderEnabled {
		if notifications, err = push.New(ctx, store, pushContact(), publicnet.NewClient(10*time.Second)); err != nil {
			return fmt.Errorf("set up browser notifications: %w", err)
		}
		reminders = &reminder.Deps{
			Users:         reminder.NewAllowedUsers(store, accounts),
			Streak:        params.Scheduler,
			Dedup:         store,
			Settings:      settings,
			Browser:       notifications,
			Preferences:   store,
			DefaultLocale: botLocale,
			Now:           time.Now,
		}
		if config.BotToken != "" {
			reminders.Telegram = bot
		}
	}
	params.Metrics = observability.Register(coord, config.MetricsListen)
	params.OTP = loginCodes
	params.BotSignIn = config.BotToken != ""
	params.Access = accounts
	if config.BotToken != "" || reminderEnabled {
		params.ReminderSettings = settings
	}
	if notifications != nil {
		params.Push = notifications
	}
	if adminEnabled {
		params.AdminUserID = adminID
		if reminders != nil {
			adminReminders := reminder.NewAdmin(reminders)
			params.AdminReminderStatus = adminReminders
			params.AdminReminderTrigger = adminReminders
		}
	}
	web, err := webapp.NewServer(config.UIListen, params)
	if err != nil {
		return err
	}
	coord.Register(web)
	if config.BotToken == "" {
		slog.Info("BOT_TOKEN is empty, running the web app without the Telegram bot; the sign-in-code command signs in the first device")
	} else {
		coord.Register(bot)
	}
	if reminders != nil {
		// The web app takes the reminder's admin page above, and in turn counts
		// what the reminder names.
		reminders.Dues = web
		coord.Register(reminder.NewServer(reminders))
	}
	return coord.Run(ctx)
}

// pushContact is what push services see as the server's operator. Apple's takes
// only a public https address or a mailto.
func pushContact() string {
	if u, err := url.Parse(config.PublicURL); err == nil && u.Scheme == "https" {
		return config.PublicURL
	}
	return "https://github.com/omegaatt36/nihon-go-fsrs"
}

func flags() []cli.Flag {
	return append(config.Flags(),
		&cli.StringFlag{
			Name:        "bot-token",
			Sources:     cli.EnvVars("BOT_TOKEN"),
			Destination: &config.BotToken,
			Usage:       "Telegram bot token; empty runs the web app alone (sign in with the sign-in-code command, --local-user-id or guest access)",
		},
		&cli.StringFlag{
			Name:        "web-app-url",
			Sources:     cli.EnvVars("WEB_APP_URL"),
			Destination: &webAppURL,
			Usage:       "public HTTPS URL of the Mini App (the UI_LISTEN server behind TLS); required with BOT_TOKEN",
		},
		&cli.StringFlag{
			Name:        "admin-user-id",
			Aliases:     []string{"admin-telegram-id"},
			Sources:     cli.EnvVars("ADMIN_USER_ID", "ADMIN_TELEGRAM_ID"),
			Destination: &adminUserID,
			Usage:       "account given access to the admin endpoints (empty = admin feature disabled)",
		},
		&cli.BoolFlag{
			Name:        "verbose",
			Sources:     cli.EnvVars("VERBOSE"),
			Destination: &verbose,
			Usage:       "verbose telebot logging",
		},
		&cli.StringFlag{
			Name:        "gemini-api-key",
			Sources:     cli.EnvVars("GEMINI_API_KEY"),
			Destination: &config.GeminiAPIKey,
			Usage:       "Gemini API key for voice chat and reading questions (empty = AI off)",
		},
		&cli.StringFlag{
			Name:        "bot-locale",
			Sources:     cli.EnvVars("BOT_LOCALE"),
			Destination: &botLocale,
			Value:       "en",
			Usage:       "bot language (en or zh-TW) for users whose Telegram language is neither, and for reminders to learners whose Mini App language is automatic",
		},
		&cli.BoolFlag{
			Name:        "reminder-enabled",
			Sources:     cli.EnvVars("REMINDER_ENABLED"),
			Destination: &reminderEnabled,
			Usage:       "enable daily reminders, as browser notifications and over the bot; per-user opt-in settings govern who receives reminders (off by default)",
		},
		&cli.Int64Flag{
			Name:        "courses-user-id",
			Sources:     cli.EnvVars("NIHONGO_COURSES_USER_ID"),
			Destination: &config.CoursesUserID,
			Usage:       "account that owns the imported courses (default ADMIN_USER_ID)",
		},
		&cli.BoolFlag{
			Name:        "join-requests-enabled",
			Sources:     cli.EnvVars("JOIN_REQUESTS_ENABLED"),
			Destination: &joinRequests,
			Usage:       "let people without an account ask for one with the --oidc-client-id provider; the admin approves each (off by default; needs --allowed-user-ids and --admin-user-id)",
		},
	)
}

func main() {
	application := bootstrap.App{
		Main:     Main,
		Flags:    flags(),
		Commands: []*cli.Command{signInCodeCommand()},
	}

	application.Run()
}
