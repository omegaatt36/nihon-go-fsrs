package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/server"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/sharedflags"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
)

var (
	config    server.Config
	devMode   bool
	devUserID int64
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	setup, err := config.Setup(ctx)
	if err != nil {
		return err
	}
	store, params := setup.Store, setup.Params
	defer store.Close()

	if devMode {
		if devUserID < 0 || !params.Allowlist.IsAuthorized(devUserID) {
			return fmt.Errorf("dev user ID must be non-negative and allowed")
		}
		params.OTP = otp.New()
		if err := otp.StartDevConsole(ctx, params.OTP, devUserID); err != nil {
			return fmt.Errorf("start dev login console: %w", err)
		}
	}
	courseOwner := config.CoursesUserID
	if courseOwner == 0 && devMode {
		courseOwner = devUserID
	}
	courseimport.AtStartup(ctx, store, params.Catalog, courseOwner, config.CoursesDir)
	accounts, err := access.New(access.Options{Allowlist: params.Allowlist, Store: store})
	if err != nil {
		return err
	}
	params.Access = accounts
	params.DevMode = devMode
	coord := coordinator.New()
	params.Metrics = observability.Register(coord, config.MetricsListen)
	web, err := webapp.NewServer(config.UIListen, params)
	if err != nil {
		return err
	}
	coord.Register(web)

	return coord.Run(ctx)
}

func flags() []cli.Flag {
	own := []cli.Flag{
		&cli.StringFlag{
			Name:        "bot-token",
			Sources:     cli.EnvVars("BOT_TOKEN"),
			Destination: &config.BotToken,
			Usage:       "Telegram bot token used to validate Mini App initData (optional in dev mode)",
		},
		&cli.StringFlag{
			Name:        "gemini-api-key",
			Sources:     cli.EnvVars("GEMINI_API_KEY"),
			Destination: &config.GeminiAPIKey,
			Usage:       "Gemini API key for voice chat and reading questions (empty = AI off; needs an admin or allowlist)",
		},
		&cli.Int64Flag{
			Name:        "courses-user-id",
			Sources:     cli.EnvVars("NIHONGO_COURSES_USER_ID"),
			Destination: &config.CoursesUserID,
			Usage:       "user ID that owns the imported courses (default DEV_USER_ID in dev mode)",
		},
	}
	return slices.Concat(config.Flags(), sharedflags.DevFlags(&devMode, &devUserID), own)
}

func main() {
	application := bootstrap.App{
		Main:  Main,
		Flags: flags(),
	}

	application.Run()
}
