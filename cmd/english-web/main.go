package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/sharedflags"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var (
	host          hosting.Config
	devMode       bool
	devUserID     int64
	coursesDir    string
	coursesUserID int64
	geminiAPIKey  string
	geminiModel   string
	dailyExplain  int
	dailyRolePlay int
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	listen, err := listenAddress(host.UIListen, host.LocalUserID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(host.AllowedUserIDs) == "" {
		host.AllowedUserIDs = ownAccounts()
	}
	signIn, err := host.SignIn()
	if err != nil {
		return err
	}
	if devMode && (devUserID < 0 || !signIn.Allowlist.IsAuthorized(devUserID)) {
		return fmt.Errorf("dev user ID must be non-negative and allowed")
	}
	store, err := host.OpenStore(ctx)
	if err != nil {
		return err
	}
	defer store.Close()

	loginCodes := otp.NewStore(store)
	if devMode {
		if err := otp.StartDevConsole(ctx, loginCodes, devUserID); err != nil {
			return fmt.Errorf("start dev login console: %w", err)
		}
	}
	adminID, _ := host.Admin()
	accounts, err := access.New(access.Options{Allowlist: signIn.Allowlist, Store: store, AdminID: adminID})
	if err != nil {
		return err
	}
	catalog := &domain.Catalog{}
	if err := loadCourses(ctx, store, catalog, adminID); err != nil {
		return err
	}

	assistant, err := ai.New(ai.Options{APIKey: geminiAPIKey, TextModel: geminiModel, Usage: store, DailyLimits: englishAILimits()})
	if err != nil {
		return fmt.Errorf("set up AI features: %w", err)
	}
	coord := coordinator.New()
	web, err := webapp.NewServer(listen, webapp.Params{
		Metrics:            observability.Register(coord, host.MetricsListen),
		Scheduler:          practice.NewScheduler(store),
		SessionRepo:        store,
		SessionCookieName:  "english_session",
		Allowlist:          signIn.Allowlist,
		Access:             accounts,
		AdminUserID:        adminID,
		Proxies:            signIn.Proxies,
		External:           signIn.External,
		Identities:         store,
		OTP:                loginCodes,
		LocalUserID:        host.LocalUserID,
		PublicURL:          host.PublicURL,
		DevMode:            devMode,
		LearnerPreferences: store,
		Courses:            store,
		Corrections:        store,
		CardSuggestions:    store,
		LessonChecks:       store,
		Milestones:         store,
		AI:                 assistant,
		Language:           &englishForMandarin,
		Drills:             englishDrills,
		ChoiceDrills:       []practice.ChoiceDrill{irregularPast},
		Catalog:            catalog,
	})
	if err != nil {
		return err
	}
	coord.Register(web)
	return coord.Run(ctx)
}

func ownAccounts() string {
	if host.LocalUserID <= 0 {
		return ""
	}
	ids := []string{strconv.FormatInt(host.LocalUserID, 10)}
	if devMode {
		ids = append(ids, strconv.FormatInt(devUserID, 10))
	}
	return strings.Join(ids, ",")
}

func englishAILimits() map[domain.AIFeature]int {
	return map[domain.AIFeature]int{
		domain.AIExplain:   dailyExplain,
		domain.AIRolePlay:  dailyRolePlay,
		domain.AIReading:   0,
		domain.AIPronounce: 0,
		domain.AILive:      0,
		domain.AIMnemonic:  0,
		domain.AIStory:     0,
	}
}

func loadCourses(ctx context.Context, store course.Store, catalog *domain.Catalog, adminID int64) error {
	owner, ok := sampleOwner()
	if ok {
		if err := importSample(ctx, store, catalog, owner); err != nil {
			return err
		}
	} else if adminID != 0 {
		owner, ok = adminID, true
		if err := offerSample(ctx, store, catalog, owner); err != nil {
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

func offerSample(ctx context.Context, store course.Store, catalog *domain.Catalog, adminID int64) error {
	courses, err := store.Courses(ctx, adminID)
	if err != nil {
		return fmt.Errorf("list the admin's courses: %w", err)
	}
	if len(courses) > 0 {
		return nil
	}
	return importSample(ctx, store, catalog, adminID)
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

func sampleOwner() (int64, bool) {
	switch {
	case host.LocalUserID != 0:
		return host.LocalUserID, true
	case devMode:
		return devUserID, true
	default:
		return 0, false
	}
}

func importSample(ctx context.Context, store course.Store, catalog *domain.Catalog, userID int64) error {
	parsed, err := course.Parse(strings.NewReader(sampleCourse), englishForMandarin.CourseRules)
	if err != nil {
		return fmt.Errorf("parse sample course: %w", err)
	}
	if _, err := store.SaveCourse(ctx, userID, catalog.BuildCourse(parsed), true); err != nil {
		return fmt.Errorf("save sample course: %w", err)
	}
	return nil
}

func flags() []cli.Flag {
	return append(slices.Concat(host.Flags("127.0.0.1:7004", "./tmp/english.db"), sharedflags.DevFlags(&devMode, &devUserID)),
		host.AdminFlag(),
		sharedflags.DailyLimitFlag(domain.AIExplain, &dailyExplain),
		sharedflags.DailyLimitFlag(domain.AIRolePlay, &dailyRolePlay),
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
		&cli.StringFlag{
			Name:        "gemini-api-key",
			Sources:     cli.EnvVars("GEMINI_API_KEY"),
			Destination: &geminiAPIKey,
			Usage:       "Gemini API key for answer explanations and role-play (empty = AI off; open to the local and dev accounts, the admin and accounts on the allowlist)",
		},
		&cli.StringFlag{
			Name:        "gemini-text-model",
			Sources:     cli.EnvVars("GEMINI_TEXT_MODEL"),
			Destination: &geminiModel,
			Value:       "gemini-helium",
			Usage:       "Gemini text model id used for answer explanations and role-play",
		},
	)
}

func main() {
	application := bootstrap.App{
		Main:     Main,
		Flags:    flags(),
		Commands: []*cli.Command{host.SignInCodeCommand()},
	}
	application.Run()
}
