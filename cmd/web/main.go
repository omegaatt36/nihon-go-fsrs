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
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/observability"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/courseimport"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var (
	metricsListen     string
	uiListen          string
	botToken          string
	allowedUserIDs    string
	oidcClientID      string
	oidcClientSecret  string
	oidcIssuer        string
	oidcName          string
	devMode           bool
	dbPath            string
	dataDir           string
	audioDir          string
	devUserID         int64
	geminiAPIKey      string
	trustForwardedFor bool
	trustedProxies    string
	geminiLiveModel   string
	geminiTextModel   string
	dailyReading      int
	dailyPronounce    int
	dailyLive         int
	dailyExplain      int
	dailyMnemonic     int
	dailyRolePlay     int
	coursesDir        string
	coursesUserID     int64
	localUserID       int64
	mcpEnabled        bool
	publicURL         string
	oauthClientHosts  string
)

func Main(ctx context.Context, _ *cli.Command) error {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	allowlist := webapp.NewAllowlist(allowedUserIDs)
	if err := allowlist.ValidateLocalUserID(localUserID); err != nil {
		return err
	}

	proxies, err := clientProxies()
	if err != nil {
		return err
	}

	loaded, err := datapack.LoadWithAudio(dataDir, audioDir)
	if err != nil {
		return fmt.Errorf("load data pack: %w", err)
	}
	datapack.LogAudioAudit(datapack.AuditAudio(loaded.Catalog, audioDir))
	quizzes := practice.BuildQuizzes(loaded.Catalog)

	store, err := sqlite.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open progress database %s: %w", dbPath, err)
	}
	defer store.Close()
	scheduler := practice.NewScheduler(store)

	var otpStore *otp.Store
	if devMode {
		if devUserID < 0 || !allowlist.IsAuthorized(devUserID) {
			return fmt.Errorf("dev user ID must be non-negative and allowed")
		}
		otpStore = otp.New()
		if err := otp.StartDevConsole(ctx, otpStore, devUserID); err != nil {
			return fmt.Errorf("start dev login console: %w", err)
		}
	}
	courseOwner := coursesUserID
	if courseOwner == 0 && devMode {
		courseOwner = devUserID
	}
	courseimport.AtStartup(ctx, store, loaded.Catalog, courseOwner, coursesDir)
	aiLimits := map[domain.AIFeature]int{
		domain.AIReading:   dailyReading,
		domain.AIPronounce: dailyPronounce,
		domain.AILive:      dailyLive,
		domain.AIExplain:   dailyExplain,
		domain.AIMnemonic:  dailyMnemonic,
		domain.AIRolePlay:  dailyRolePlay,
	}
	var accessTokens *accesstoken.Service
	if mcpEnabled {
		if accessTokens, err = accesstoken.New(store); err != nil {
			return fmt.Errorf("set up access tokens: %w", err)
		}
	}
	oauthService, err := setUpOAuth(store, accessTokens, publicURL)
	if err != nil {
		return err
	}
	externalSignIn, err := webapp.NewExternalSignIn(webapp.OIDCConfig{
		Issuer: oidcIssuer, ClientID: oidcClientID, ClientSecret: oidcClientSecret, Name: oidcName, PublicURL: publicURL,
	})
	if err != nil {
		return fmt.Errorf("set up OIDC sign-in: %w", err)
	}
	accounts, err := access.New(access.Options{Allowlist: allowlist, Store: store})
	if err != nil {
		return err
	}
	coord := coordinator.New()
	coord.Register(webapp.NewServer(uiListen, webapp.Params{
		Metrics:              observability.Register(coord, metricsListen),
		Quiz:                 quizzes.Kana,
		WordQuiz:             quizzes.Word,
		VerbQuiz:             quizzes.Verb,
		AdjectiveQuiz:        quizzes.Adjective,
		ParticleQuiz:         quizzes.Particle,
		ClozeQuiz:            quizzes.Cloze,
		KanjiQuiz:            quizzes.Kanji,
		Scheduler:            scheduler,
		SessionRepo:          store,
		Proxies:              proxies,
		BotToken:             botToken,
		Allowlist:            allowlist,
		Access:               accounts,
		OTP:                  otpStore,
		External:             externalSignIn,
		Identities:           store,
		LocalUserID:          localUserID,
		DevMode:              devMode,
		AudioDir:             audioDir,
		GeminiAPIKey:         geminiAPIKey,
		GeminiLiveModel:      geminiLiveModel,
		GeminiTextModel:      geminiTextModel,
		AIUsage:              store,
		AIDailyLimits:        aiLimits,
		WordMnemonics:        store,
		LearnerPreferences:   store,
		LiveSessions:         store,
		MissionHistory:       store,
		LiveReviews:          store,
		Courses:              store,
		Corrections:          store,
		CardSuggestions:      store,
		LessonChecks:         store,
		Milestones:           store,
		Mistakes:             store,
		Catalog:              loaded.Catalog,
		ReadingSources:       loaded.ReadingSources,
		DataPackFiles:        loaded.Files,
		DataPackAttribution:  loaded.Attribution,
		AudioPackFiles:       loaded.AudioFiles,
		AudioPackAttribution: loaded.AudioAttribution,
		AudioPackClips:       loaded.AudioPackClips,
		AccessTokens:         accessTokens,
		OAuth:                oauthService,
		PublicURL:            publicURL,
		OAuthClientHosts:     strings.Split(oauthClientHosts, ","),
	}))

	return coord.Run(ctx)
}

// clientProxies says where the client's address comes from behind a proxy.
func clientProxies() (webapp.Proxies, error) {
	trusted, err := webapp.ParseTrustedProxies(trustedProxies)
	if err != nil {
		return webapp.Proxies{}, fmt.Errorf("check TRUSTED_PROXIES: %w", err)
	}
	return webapp.Proxies{Trusted: trusted, TrustLast: trustForwardedFor}, nil
}

func flags() []cli.Flag {
	return []cli.Flag{
		bootstrap.MetricsFlag(&metricsListen),
		&cli.StringFlag{
			Name:        "ui-listen",
			Sources:     cli.EnvVars("UI_LISTEN"),
			Destination: &uiListen,
			Value:       ":7003",
			Usage:       "local address the Mini App HTTP server binds to",
		},
		&cli.StringFlag{
			Name:        "bot-token",
			Sources:     cli.EnvVars("BOT_TOKEN"),
			Destination: &botToken,
			Usage:       "Telegram bot token used to validate Mini App initData (optional in dev mode)",
		},
		&cli.StringFlag{
			Name:        "allowed-user-ids",
			Aliases:     []string{"allowed-telegram-ids"},
			Sources:     cli.EnvVars("ALLOWED_USER_IDS", "ALLOWED_TELEGRAM_IDS"),
			Destination: &allowedUserIDs,
			Usage:       "comma-separated account IDs allowed to sign in, a Telegram ID for a Telegram account; when set, audio clips also need a signed-in session (empty = unrestricted, no limit)",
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
		&cli.StringFlag{
			Name:        "data-dir",
			Sources:     cli.EnvVars("NIHONGO_DATA_DIR"),
			Destination: &dataDir,
			Usage:       "directory containing optional external data pack JSON files (words.json, kanji.json, particles.json, cloze.json, kana-audio.json, grammar/*.json, reading-sources.json)",
		},
		&cli.StringFlag{
			Name:        "audio-dir",
			Sources:     cli.EnvVars("NIHONGO_AUDIO_DIR"),
			Destination: &audioDir,
			Usage:       "directory holding the mp3 clips served under /ui/static/audio/ (empty = audio requests 404)",
		},
		&cli.StringFlag{
			Name:        "gemini-api-key",
			Sources:     cli.EnvVars("GEMINI_API_KEY"),
			Destination: &geminiAPIKey,
			Usage:       "Gemini API key for voice chat and reading questions (empty = AI off; needs an admin or allowlist)",
		},
		&cli.StringFlag{
			Name:        "gemini-live-model",
			Sources:     cli.EnvVars("GEMINI_LIVE_MODEL"),
			Destination: &geminiLiveModel,
			Value:       "gemini-4-live",
			Usage:       "Gemini Live model id used for voice chat",
		},
		&cli.StringFlag{
			Name:        "gemini-text-model",
			Aliases:     []string{"gemini-reading-model"},
			Sources:     cli.EnvVars("GEMINI_TEXT_MODEL", "GEMINI_READING_MODEL"),
			Destination: &geminiTextModel,
			Value:       "gemini-helium",
			Usage:       "Gemini text model id used for reading questions, pronunciation scoring, answer explanations and word memory aids",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-reading",
			Sources:     cli.EnvVars("GEMINI_DAILY_READING"),
			Destination: &dailyReading,
			Value:       domain.DefaultAIDailyLimit(domain.AIReading),
			Usage:       "reading questions each learner may ask per local day (0 = off)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-pronounce",
			Sources:     cli.EnvVars("GEMINI_DAILY_PRONOUNCE"),
			Destination: &dailyPronounce,
			Value:       domain.DefaultAIDailyLimit(domain.AIPronounce),
			Usage:       "pronunciation scorings each learner may request per local day (0 = off)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-live",
			Sources:     cli.EnvVars("GEMINI_DAILY_LIVE"),
			Destination: &dailyLive,
			Value:       domain.DefaultAIDailyLimit(domain.AILive),
			Usage:       "voice chat sessions each learner may start per local day; the admin is exempt (0 = off for everyone)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-explain",
			Sources:     cli.EnvVars("GEMINI_DAILY_EXPLAIN"),
			Destination: &dailyExplain,
			Value:       domain.DefaultAIDailyLimit(domain.AIExplain),
			Usage:       "wrong-answer explanations each learner may request per local day (0 = off)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-mnemonic",
			Sources:     cli.EnvVars("GEMINI_DAILY_MNEMONIC"),
			Destination: &dailyMnemonic,
			Value:       domain.DefaultAIDailyLimit(domain.AIMnemonic),
			Usage:       "weak-word memory aids each learner may request per local day (0 = off)",
		},
		&cli.IntFlag{
			Name:        "gemini-daily-role-play",
			Sources:     cli.EnvVars("GEMINI_DAILY_ROLE_PLAY"),
			Destination: &dailyRolePlay,
			Value:       domain.DefaultAIDailyLimit(domain.AIRolePlay),
			Usage:       "role-play partner replies each learner may get per local day (0 = off)",
		},
		&cli.BoolFlag{
			Name:        "trust-forwarded-for",
			Sources:     cli.EnvVars("TRUST_FORWARDED_FOR"),
			Destination: &trustForwardedFor,
			Usage:       "take the client address from the last X-Forwarded-For entry; enable only behind exactly one reverse proxy that sets it, else use --trusted-proxies",
		},
		&cli.StringFlag{
			Name:        "trusted-proxies",
			Sources:     cli.EnvVars("TRUSTED_PROXIES"),
			Destination: &trustedProxies,
			Usage:       "comma-separated addresses and networks of the reverse proxies in front of the server; the client is the last X-Forwarded-For entry that is not one of them",
		},
		&cli.StringFlag{
			Name:        "courses-dir",
			Sources:     cli.EnvVars("NIHONGO_COURSES_DIR"),
			Destination: &coursesDir,
			Usage:       "directory of textbook course JSON files to import at startup (off when empty)",
		},
		&cli.Int64Flag{
			Name:        "courses-user-id",
			Sources:     cli.EnvVars("NIHONGO_COURSES_USER_ID"),
			Destination: &coursesUserID,
			Usage:       "user ID that owns the imported courses (default DEV_USER_ID in dev mode)",
		},
		&cli.Int64Flag{
			Name:        "local-user-id",
			Sources:     cli.EnvVars("LOCAL_USER_ID"),
			Destination: &localUserID,
			Usage:       "sign every visitor into this account with one tap, no Telegram needed (0 = off); anyone who can reach the server gets in, so bind to localhost or put your own sign-in in front",
		},
		&cli.BoolFlag{
			Name:        "mcp-enabled",
			Sources:     cli.EnvVars("MCP_ENABLED"),
			Destination: &mcpEnabled,
			Usage:       "let signed-in learners connect AI assistants that read their progress, read-only",
		},
		&cli.StringFlag{
			Name:        "oidc-client-id",
			Sources:     cli.EnvVars("OIDC_CLIENT_ID"),
			Destination: &oidcClientID,
			Usage:       "client ID from Google or another OpenID Connect provider; lets learners link that account and sign in with it (empty = off)",
		},
		&cli.StringFlag{
			Name:        "oidc-client-secret",
			Sources:     cli.EnvVars("OIDC_CLIENT_SECRET"),
			Destination: &oidcClientSecret,
			Usage:       "client secret that goes with --oidc-client-id",
		},
		&cli.StringFlag{
			Name:        "oidc-issuer",
			Sources:     cli.EnvVars("OIDC_ISSUER"),
			Destination: &oidcIssuer,
			Value:       "https://accounts.google.com",
			Usage:       "OpenID Connect provider the client belongs to",
		},
		&cli.StringFlag{
			Name:        "oidc-name",
			Sources:     cli.EnvVars("OIDC_NAME"),
			Destination: &oidcName,
			Usage:       "provider name on the sign-in button (default: Google, or the issuer's host)",
		},
		&cli.StringFlag{
			Name:        "public-url",
			Sources:     cli.EnvVars("PUBLIC_URL"),
			Destination: &publicURL,
			Usage:       "address learners reach the server at, such as https://nihongo.example.com; with --mcp-enabled it lets AI apps such as Claude and ChatGPT sign in with OAuth, and --oidc-client-id needs it",
		},
		&cli.StringFlag{
			Name:        "mcp-oauth-client-hosts",
			Sources:     cli.EnvVars("MCP_OAUTH_CLIENT_HOSTS"),
			Destination: &oauthClientHosts,
			Value:       strings.Join(webapp.DefaultOAuthClientHosts, ","),
			Usage:       "comma-separated hosts whose AI apps may sign in with OAuth, matched against the host of the app's client ID URL; * allows any",
		},
		&cli.StringFlag{
			Name:        "db-path",
			Sources:     cli.EnvVars("DB_PATH"),
			Destination: &dbPath,
			Value:       "./tmp/nihon-go.db",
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

// setUpOAuth builds the OAuth server AI apps sign in with; nil without
// access tokens or a public URL.
func setUpOAuth(store oauth.GrantStore, tokens *accesstoken.Service, publicURL string) (*oauth.Service, error) {
	if tokens == nil || publicURL == "" {
		return nil, nil
	}
	resource, err := webapp.MCPResource(publicURL)
	if err != nil {
		return nil, fmt.Errorf("check PUBLIC_URL: %w", err)
	}
	service, err := oauth.New(store, tokens, resource)
	if err != nil {
		return nil, fmt.Errorf("set up oauth: %w", err)
	}
	return service, nil
}
