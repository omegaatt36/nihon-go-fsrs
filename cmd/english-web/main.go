// Command english-web is a prototype second study app: English for Mandarin
// speakers, built from the shared core and the web package with nothing
// Japanese switched on. docs/upstream.md describes what it is testing.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var (
	uiListen      string
	devMode       bool
	devUserID     int64
	localUserID   int64
	dbPath        string
	coursesDir    string
	coursesUserID int64
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	allowlist := webapp.NewAllowlist("")
	store, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open progress database %s: %w", dbPath, err)
	}
	defer store.Close()

	otpStore := otp.New()
	if devMode {
		if devUserID < 0 {
			return fmt.Errorf("dev user ID must be non-negative")
		}
		if err := otp.StartDevConsole(otpStore, devUserID); err != nil {
			return fmt.Errorf("start dev login console: %w", err)
		}
	}
	// No built-in words: every word the learner drills comes from a course.
	catalog := &domain.Catalog{}
	if owner, ok := sampleOwner(); ok {
		if err := importSample(ctx, store, catalog, owner); err != nil {
			return err
		}
	}
	courseOwner := coursesUserID
	if courseOwner == 0 && devMode {
		courseOwner = devUserID
	}
	courseimport.AtStartupFor(ctx, store, catalog, courseOwner, coursesDir, englishForMandarin.CourseRules)

	coord := coordinator.New()
	coord.Register(webapp.NewServer(uiListen, webapp.Params{
		Scheduler:          practice.NewScheduler(store),
		SessionRepo:        store,
		Allowlist:          allowlist,
		OTP:                otpStore,
		CodeSignIn:         devMode,
		LocalUserID:        localUserID,
		DevMode:            devMode,
		LearnerPreferences: store,
		Courses:            store,
		Corrections:        store,
		CardSuggestions:    store,
		LessonChecks:       store,
		Language:           &englishForMandarin,
		Drills:             englishDrills,
		Catalog:            catalog,
	}))
	return coord.Run(ctx)
}

// sampleOwner is the account the sample course goes to: the one-tap local
// account, or the dev account in dev mode.
func sampleOwner() (int64, bool) {
	switch {
	case localUserID != 0:
		return localUserID, true
	case devMode:
		return devUserID, true
	default:
		return 0, false
	}
}

// importSample stores the sample course for userID, replacing its earlier
// copy, so every start gives the learner the same lessons.
func importSample(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog, userID int64) error {
	parsed, err := domain.ParseCourseFor(strings.NewReader(sampleCourse), englishForMandarin.CourseRules)
	if err != nil {
		return fmt.Errorf("parse sample course: %w", err)
	}
	if _, err := store.SaveCourse(ctx, userID, catalog.BuildCourse(parsed), true); err != nil {
		return fmt.Errorf("save sample course: %w", err)
	}
	return nil
}

func flags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{
			Name:        "ui-listen",
			Sources:     cli.EnvVars("UI_LISTEN"),
			Destination: &uiListen,
			Value:       ":7004",
			Usage:       "local address the web app binds to",
		},
		&cli.BoolFlag{
			Name:        "dev-mode",
			Sources:     cli.EnvVars("DEV_MODE"),
			Destination: &devMode,
			Usage:       "enable local development settings and issue a login code",
		},
		&cli.Int64Flag{
			Name:        "dev-user-id",
			Sources:     cli.EnvVars("DEV_USER_ID"),
			Destination: &devUserID,
			Usage:       "user ID for the dev login code (default 0)",
		},
		&cli.Int64Flag{
			Name:        "local-user-id",
			Sources:     cli.EnvVars("LOCAL_USER_ID"),
			Destination: &localUserID,
			Usage:       "sign every visitor into this account with one tap (0 = off); bind to localhost",
		},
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
			Usage:       "user ID that owns the imported courses (default DEV_USER_ID in dev mode)",
		},
		&cli.StringFlag{
			Name:        "db-path",
			Sources:     cli.EnvVars("DB_PATH"),
			Destination: &dbPath,
			Value:       "./tmp/english.db",
			Usage:       "path to the SQLite progress database (\":memory:\" for a disposable run)",
		},
	}
}

func main() {
	application := bootstrap.App{
		Main:  Main,
		Flags: flags(),
	}
	application.Run()
}
