package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/sharedflags"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var (
	config        hosting.Config
	devMode       bool
	devUserID     int64
	coursesDir    string
	coursesUserID int64
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := keepLocal(); err != nil {
		return err
	}
	host, err := config.Open(ctx)
	if err != nil {
		return err
	}
	defer host.Close()

	grammar, err := workEnglishGrammar()
	if err != nil {
		return err
	}
	params := host.Params()
	if devMode {
		if devUserID < 0 || !params.Allowlist.IsAuthorized(devUserID) {
			return fmt.Errorf("dev user ID must be non-negative and allowed")
		}
		if err := otp.StartDevConsole(ctx, host.SignInOTP, devUserID); err != nil {
			return fmt.Errorf("start dev login console: %w", err)
		}
	}
	if err := loadCourses(ctx, course.Textbooks(host.Store), &domain.Catalog{}, host.AdminID); err != nil {
		return err
	}
	params.DevMode = devMode
	params.SessionCookieName = "english_session"
	params.AppName = "english-fsrs"
	params.Language = englishForMandarin
	params.LanguageParts = func(h webpart.Host) webpart.Parts { return englishParts(h, grammar, host.Store, host.Store) }
	params.Drills = englishDrills
	params.ChoiceDrills = []drill.ChoiceDrill{irregularPast}
	params.Mnemonics = host.Store
	return host.Run(ctx, params)
}

func keepLocal() error {
	if devMode {
		return config.KeepLocal(devUserID)
	}
	return config.KeepLocal()
}

func loadCourses(ctx context.Context, store course.Store, catalog *domain.Catalog, adminID int64) error {
	owner, ok := mainAccount(adminID)
	if ok {
		if err := importWorkEnglish(ctx, store, catalog, owner); err != nil {
			return err
		}
	}
	if coursesUserID != 0 {
		owner, ok = coursesUserID, coursesUserID > 0
	}
	if ok {
		courseimport.Importer{
			Store: store, Rules: englishForMandarin.CourseRules, Build: catalog.BuildCourse, Key: domain.CourseEntryKey,
		}.AtStartup(ctx, owner, coursesDir)
	} else if strings.TrimSpace(coursesDir) != "" {
		slog.WarnContext(ctx, "course import skipped: set --courses-user-id to a positive account ID")
	}
	return nil
}

func mainAccount(adminID int64) (int64, bool) {
	switch {
	case config.LocalUserID != 0:
		return config.LocalUserID, true
	case devMode:
		return devUserID, true
	default:
		return adminID, adminID != 0
	}
}

func flags() []cli.Flag {
	settings := slices.Concat(
		config.Settings("127.0.0.1:7004", "./tmp/english.db"),
		config.AgentSettings(),
		config.AISettings(ai.Explain, ai.RolePlay, ai.Mnemonic, ai.Reading, ai.Live),
		[]hosting.Setting{config.AdminSetting(), config.ReminderSetting()},
	)
	return append(append(bootstrap.HostingFlags(settings...), sharedflags.DevFlags(&devMode, &devUserID)...),
		&cli.StringFlag{
			Name:        "courses-dir",
			Sources:     cli.EnvVars("NIHONGO_COURSES_DIR"),
			Destination: &coursesDir,
			Usage:       "directory of English course files to import at startup (off when empty)",
		},
		&cli.Int64Flag{
			Name:        "courses-user-id",
			Sources:     cli.EnvVars("NIHONGO_COURSES_USER_ID"),
			Destination: &coursesUserID,
			Usage:       "user ID that owns the imported courses (defaults to the local account, then the dev account, then the admin)",
		},
	)
}

func main() {
	application := bootstrap.App{
		Main:     Main,
		Flags:    flags(),
		Commands: []*cli.Command{bootstrap.SignInCodeCommand(&config)},
	}
	application.Run()
}
