package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/server"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	telegrambot "github.com/omegaatt36/nihon-go-fsrs/internal/app/bot"
)

var (
	config    server.Config
	webAppURL string
	verbose   bool
	botLocale string
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	setup, err := config.Setup(ctx)
	if err != nil {
		return err
	}
	defer setup.Close()
	params := setup.Params

	if config.BotToken != "" && webAppURL == "" {
		return fmt.Errorf("WEB_APP_URL is required when BOT_TOKEN is set")
	}
	courseOwner := config.CoursesUserID
	if courseOwner == 0 {
		courseOwner = setup.AdminID
	}
	config.ImportCourses(ctx, setup.Store, setup.Catalog, courseOwner)

	setup.ReminderLocale = botLocale
	if config.BotToken == "" {
		slog.Info("BOT_TOKEN is empty, running the web app without the Telegram bot; the sign-in-code command signs in the first device")
	} else {
		bot := telegrambot.NewServer(telegrambot.Config{
			BotToken:      config.BotToken,
			WebAppURL:     webAppURL,
			OTP:           setup.SignInOTP,
			Access:        setup.Accounts,
			Verbose:       verbose,
			DefaultLocale: botLocale,
		})
		setup.Telegram = bot
		setup.Register(bot)
		params.BotSignIn = true
		params.ReminderSettings = sqlite.ReminderSettingsStore{Store: setup.Store}
	}
	return setup.Run(ctx, params)
}

func flags() []cli.Flag {
	return append(append(config.Flags(), bootstrap.HostingFlags(config.AdminSetting(), config.ReminderSetting(), config.JoinRequestSetting())...),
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
		&cli.BoolFlag{
			Name:        "verbose",
			Sources:     cli.EnvVars("VERBOSE"),
			Destination: &verbose,
			Usage:       "verbose telebot logging",
		},
		&cli.StringFlag{
			Name:        "bot-locale",
			Sources:     cli.EnvVars("BOT_LOCALE"),
			Destination: &botLocale,
			Value:       "en",
			Usage:       "bot language (en or zh-TW) for users whose Telegram language is neither, and for reminders to learners whose Mini App language is automatic",
		},
		&cli.Int64Flag{
			Name:        "courses-user-id",
			Sources:     cli.EnvVars("NIHONGO_COURSES_USER_ID"),
			Destination: &config.CoursesUserID,
			Usage:       "account that owns the imported courses (default ADMIN_USER_ID)",
		},
	)
}

func main() {
	application := bootstrap.App{
		Main:     Main,
		Flags:    flags(),
		Commands: []*cli.Command{bootstrap.SignInCodeCommand(&config.Config)},
	}

	application.Run()
}
