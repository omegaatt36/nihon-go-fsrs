package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/server"
	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	telegrambot "github.com/omegaatt36/nihon-go-fsrs/internal/app/bot"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/reminder"
)

var (
	config       server.Config
	webAppURL    string
	verbose      bool
	botLocale    string
	joinRequests bool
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
	adminID, adminEnabled := config.Admin()
	accounts, err := access.New(access.Options{Allowlist: params.Allowlist, Store: store, AdminID: adminID, Requests: joinRequests})
	if err != nil && joinRequests {
		return fmt.Errorf("JOIN_REQUESTS_ENABLED needs ALLOWED_USER_IDS and an ADMIN_USER_ID on that list: %w", err)
	}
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
	bot := telegrambot.NewServer(telegrambot.Config{
		BotToken:      config.BotToken,
		WebAppURL:     webAppURL,
		OTP:           loginCodes,
		Access:        accounts,
		Verbose:       verbose,
		DefaultLocale: botLocale,
	})
	params.Metrics = observability.Register(coord, config.MetricsListen)
	params.OTP = loginCodes
	params.BotSignIn = config.BotToken != ""
	params.Access = accounts
	if config.BotToken != "" {
		params.ReminderSettings = sqlite.ReminderSettingsStore{Store: store}
	}
	if adminEnabled {
		params.AdminUserID = adminID
	}
	reminders, err := config.Reminders(ctx, store, &params, botLocale)
	if err != nil {
		return err
	}
	if reminders != nil && config.BotToken != "" {
		reminders.Telegram = bot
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
		reminders.Dues = web
		coord.Register(reminder.NewServer(reminders))
	}
	return coord.Run(ctx)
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
		config.AdminFlag(),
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
		config.ReminderFlag(),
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
		Commands: []*cli.Command{config.SignInCodeCommand()},
	}

	application.Run()
}
