// Command english-web is a prototype second study app: English for Mandarin
// speakers, built from the shared core and the web package with nothing
// Japanese switched on. docs/upstream.md describes what it is testing.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var (
	metricsListen string
	uiListen      string
	devMode       bool
	devUserID     int64
	localUserID   int64
	dbPath        string
	coursesDir    string
	coursesUserID int64
	geminiAPIKey  string
	geminiModel   string
	dailyExplain  int
	dailyRolePlay int
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	listen, err := listenAddress(uiListen, localUserID)
	if err != nil {
		return err
	}
	allowlist := webapp.NewAllowlist(allowedUsers())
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
	if err := loadCourses(ctx, store, catalog); err != nil {
		return err
	}

	coord := coordinator.New()
	coord.Register(webapp.NewServer(listen, webapp.Params{
		Metrics:            observability.Register(coord, metricsListen),
		Scheduler:          practice.NewScheduler(store),
		SessionRepo:        store,
		SessionCookieName:  "english_session",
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
		Milestones:         store,
		GeminiAPIKey:       geminiAPIKey,
		GeminiTextModel:    geminiModel,
		AIUsage:            store,
		AIDailyLimits:      englishAILimits(),
		Language:           &englishForMandarin,
		Drills:             englishDrills,
		Catalog:            catalog,
	}))
	return coord.Run(ctx)
}

// allowedUsers lists the accounts the app serves when one-tap sign-in is on:
// the local account and, in dev mode, the dev account. The list also opens
// the AI features to them, which an unrestricted allowlist keeps closed.
// Empty serves every account and keeps AI to dev mode.
func allowedUsers() string {
	if localUserID <= 0 {
		return ""
	}
	ids := []string{strconv.FormatInt(localUserID, 10)}
	if devMode {
		ids = append(ids, strconv.FormatInt(devUserID, 10))
	}
	return strings.Join(ids, ",")
}

// englishAILimits offers the AI features that work for English today: answer
// explanations for the sentence drill and role-play. The others build on
// Japanese words, readings or audio, so they stay off.
func englishAILimits() map[domain.AIFeature]int {
	return map[domain.AIFeature]int{
		domain.AIExplain:   dailyExplain,
		domain.AIRolePlay:  dailyRolePlay,
		domain.AIReading:   0,
		domain.AIPronounce: 0,
		domain.AILive:      0,
		domain.AIMnemonic:  0,
	}
}

func loadCourses(ctx context.Context, store domain.CourseStore, catalog *domain.Catalog) error {
	owner, ok := sampleOwner()
	if ok {
		if err := importSample(ctx, store, catalog, owner); err != nil {
			return err
		}
	}
	if coursesUserID != 0 {
		owner, ok = coursesUserID, coursesUserID > 0
	}
	if ok {
		courseimport.AtStartupFor(ctx, store, catalog, owner, coursesDir, englishForMandarin.CourseRules)
	} else if strings.TrimSpace(coursesDir) != "" {
		slog.WarnContext(ctx, "course import skipped: set --courses-user-id to a positive account ID")
	}
	return nil
}

func listenAddress(addr string, localID int64) (string, error) {
	if localID < 0 {
		return "", fmt.Errorf("local user ID must be non-negative")
	}
	if localID == 0 {
		return addr, nil
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", fmt.Errorf("parse UI listen address: %w", err)
	}
	if host == "localhost" {
		return net.JoinHostPort("127.0.0.1", port), nil
	}
	if !net.ParseIP(host).IsLoopback() {
		return "", fmt.Errorf("one-tap sign-in requires a loopback address for --ui-listen")
	}
	return addr, nil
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
		bootstrap.MetricsFlag(&metricsListen),
		&cli.StringFlag{
			Name:        "ui-listen",
			Sources:     cli.EnvVars("UI_LISTEN"),
			Destination: &uiListen,
			Value:       "127.0.0.1:7004",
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
			Usage:       "user ID that owns the imported courses (defaults to the local account, then the dev account)",
		},
		&cli.StringFlag{
			Name:        "gemini-api-key",
			Sources:     cli.EnvVars("GEMINI_API_KEY"),
			Destination: &geminiAPIKey,
			Usage:       "Gemini API key for answer explanations and role-play (empty = AI off; needs --local-user-id or --dev-mode)",
		},
		&cli.StringFlag{
			Name:        "gemini-text-model",
			Sources:     cli.EnvVars("GEMINI_TEXT_MODEL"),
			Destination: &geminiModel,
			Value:       "gemini-4-hydrogen",
			Usage:       "Gemini text model id used for answer explanations and role-play",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-explain",
			Sources:     cli.EnvVars("GEMINI_DAILY_EXPLAIN"),
			Destination: &dailyExplain,
			Value:       domain.DefaultAIDailyLimit(domain.AIExplain),
			Usage:       "wrong-answer explanations each learner may request per local day (0 = off)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-role-play",
			Sources:     cli.EnvVars("GEMINI_DAILY_ROLE_PLAY"),
			Destination: &dailyRolePlay,
			Value:       domain.DefaultAIDailyLimit(domain.AIRolePlay),
			Usage:       "role-play partner replies each learner may get per local day (0 = off)",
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
