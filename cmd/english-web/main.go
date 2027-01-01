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
	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/observability"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var (
	host          hosting.Config
	devMode       bool
	devUserID     int64
	coursesDir    string
	coursesUserID int64
	geminiAPIKey  string
	geminiModel   string
	liveModel     string
	dailyExplain  int
	dailyRolePlay int
	dailyMnemonic int
	dailyLive     int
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

	assistant, err := ai.New(ai.Options{APIKey: geminiAPIKey, TextModel: geminiModel, LiveModel: liveModel, Usage: store, DailyLimits: englishAILimits()})
	if err != nil {
		return fmt.Errorf("set up AI features: %w", err)
	}
	tokens, grants, err := host.AgentAccess(store)
	if err != nil {
		return err
	}
	coord := coordinator.New()
	params := webapp.Params{
		Metrics:            observability.Register(coord, host.MetricsListen),
		Scheduler:          practice.NewScheduler(store, drill.CoursePolicy()),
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
		LiveSessions:       store,
		MissionHistory:     store,
		LiveReviews:        store,
		Courses:            store,
		Corrections:        store,
		CardSuggestions:    store,
		LessonChecks:       store,
		Milestones:         store,
		Mnemonics:          store,
		AI:                 assistant,
		AccessTokens:       tokens,
		OAuth:              grants,
		OAuthClientHosts:   host.OAuthHosts(),
		AppName:            "english-fsrs",
		Language:           englishForMandarin,
		Drills:             englishDrills,
		LanguageParts:      englishParts,
		ChoiceDrills:       []drill.ChoiceDrill{irregularPast},
	}
	reminders, err := host.Reminders(ctx, store, &params, englishForMandarin.LearnerLanguages[0])
	if err != nil {
		return err
	}
	web, err := webapp.NewServer(listen, params)
	if err != nil {
		return err
	}
	coord.Register(web)
	if reminders != nil {
		reminders.Dues = web
		coord.Register(reminder.NewServer(reminders))
	}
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

func englishAILimits() map[ai.Feature]int {
	return map[ai.Feature]int{
		ai.Explain:   dailyExplain,
		ai.RolePlay:  dailyRolePlay,
		ai.Reading:   0,
		ai.Pronounce: 0,
		ai.Live:      dailyLive,
		ai.Mnemonic:  dailyMnemonic,
		ai.Story:     0,
	}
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

func mainAccount(adminID int64) (int64, bool) {
	switch {
	case host.LocalUserID != 0:
		return host.LocalUserID, true
	case devMode:
		return devUserID, true
	default:
		return adminID, adminID != 0
	}
}

func flags() []cli.Flag {
	return append(slices.Concat(host.Flags("127.0.0.1:7004", "./tmp/english.db"), host.AgentFlags(), sharedflags.DevFlags(&devMode, &devUserID)),
		host.AdminFlag(),
		host.ReminderFlag(),
		sharedflags.DailyLimitFlag(ai.Explain, &dailyExplain),
		sharedflags.DailyLimitFlag(ai.RolePlay, &dailyRolePlay),
		sharedflags.DailyLimitFlag(ai.Mnemonic, &dailyMnemonic),
		sharedflags.DailyLimitFlag(ai.Live, &dailyLive),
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
			Usage:       "Gemini API key for answer explanations, memory aids, role-play and voice chat (empty = AI off; open to the local and dev accounts, the admin and accounts on the allowlist)",
		},
		&cli.StringFlag{
			Name:        "gemini-text-model",
			Sources:     cli.EnvVars("GEMINI_TEXT_MODEL"),
			Destination: &geminiModel,
			Value:       "gemini-helium",
			Usage:       "Gemini text model id used for answer explanations, memory aids, role-play and the review of a voice chat",
		},
		&cli.StringFlag{
			Name:        "gemini-live-model",
			Sources:     cli.EnvVars("GEMINI_LIVE_MODEL"),
			Destination: &liveModel,
			Value:       "gemini-4-live",
			Usage:       "Gemini Live model id used for voice chat",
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
