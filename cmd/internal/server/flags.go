package server

import (
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Config holds the settings cmd/bot and cmd/web share. BotToken, GeminiAPIKey
// and CoursesUserID have no flag here, since their help differs between the two.
type Config struct {
	MetricsListen     string
	UIListen          string
	AllowedUserIDs    string
	DataDir           string
	AudioDir          string
	GeminiLiveModel   string
	GeminiTextModel   string
	TrustForwardedFor bool
	TrustedProxies    string
	CoursesDir        string
	LocalUserID       int64
	MCPEnabled        bool
	OIDCClientID      string
	OIDCClientSecret  string
	OIDCIssuer        string
	OIDCName          string
	PublicURL         string
	OAuthClientHosts  string
	DBPath            string

	BotToken      string
	GeminiAPIKey  string
	CoursesUserID int64

	dailyReading   int
	dailyPronounce int
	dailyLive      int
	dailyExplain   int
	dailyMnemonic  int
	dailyRolePlay  int
	dailyStory     int
}

// Flags are the command line flags that fill in c.
func (c *Config) Flags() []cli.Flag {
	return []cli.Flag{
		bootstrap.MetricsFlag(&c.MetricsListen),
		&cli.StringFlag{
			Name:        "ui-listen",
			Sources:     cli.EnvVars("UI_LISTEN"),
			Destination: &c.UIListen,
			Value:       ":7003",
			Usage:       "local address the Mini App HTTP server binds to",
		},
		&cli.StringFlag{
			Name:        "allowed-user-ids",
			Aliases:     []string{"allowed-telegram-ids"},
			Sources:     cli.EnvVars("ALLOWED_USER_IDS", "ALLOWED_TELEGRAM_IDS"),
			Destination: &c.AllowedUserIDs,
			Usage:       "comma-separated account IDs allowed to sign in, a Telegram ID for a Telegram account; when set, audio clips also need a signed-in session (empty = unrestricted, no limit)",
		},
		&cli.StringFlag{
			Name:        "data-dir",
			Sources:     cli.EnvVars("NIHONGO_DATA_DIR"),
			Destination: &c.DataDir,
			Usage:       "directory containing optional external data pack JSON files (words.json, kanji.json, particles.json, cloze.json, kana-audio.json, grammar/*.json, reading-sources.json)",
		},
		&cli.StringFlag{
			Name:        "audio-dir",
			Sources:     cli.EnvVars("NIHONGO_AUDIO_DIR"),
			Destination: &c.AudioDir,
			Usage:       "directory holding the mp3 clips served under /ui/static/audio/ (empty = audio requests 404)",
		},
		&cli.StringFlag{
			Name:        "gemini-live-model",
			Sources:     cli.EnvVars("GEMINI_LIVE_MODEL"),
			Destination: &c.GeminiLiveModel,
			Value:       "gemini-4-live",
			Usage:       "Gemini Live model id used for voice chat",
		},
		&cli.StringFlag{
			Name:        "gemini-text-model",
			Aliases:     []string{"gemini-reading-model"},
			Sources:     cli.EnvVars("GEMINI_TEXT_MODEL", "GEMINI_READING_MODEL"),
			Destination: &c.GeminiTextModel,
			Value:       "gemini-helium",
			Usage:       "Gemini text model id used for reading questions, pronunciation scoring, answer explanations, word memory aids and short texts",
		},
		&cli.BoolFlag{
			Name:        "trust-forwarded-for",
			Sources:     cli.EnvVars("TRUST_FORWARDED_FOR"),
			Destination: &c.TrustForwardedFor,
			Usage:       "take the client address from the last X-Forwarded-For entry; enable only behind exactly one reverse proxy that sets it, else use --trusted-proxies",
		},
		&cli.StringFlag{
			Name:        "trusted-proxies",
			Sources:     cli.EnvVars("TRUSTED_PROXIES"),
			Destination: &c.TrustedProxies,
			Usage:       "comma-separated addresses and networks of the reverse proxies in front of the server; the client is the last X-Forwarded-For entry that is not one of them",
		},
		&cli.StringFlag{
			Name:        "courses-dir",
			Sources:     cli.EnvVars("NIHONGO_COURSES_DIR"),
			Destination: &c.CoursesDir,
			Usage:       "directory of textbook course JSON files to import at startup (off when empty)",
		},
		&cli.Int64Flag{
			Name:        "local-user-id",
			Sources:     cli.EnvVars("LOCAL_USER_ID"),
			Destination: &c.LocalUserID,
			Usage:       "sign every visitor into this account with one tap, no Telegram needed (0 = off); anyone who can reach the server gets in, so bind to localhost or put your own sign-in in front",
		},
		&cli.BoolFlag{
			Name:        "mcp-enabled",
			Sources:     cli.EnvVars("MCP_ENABLED"),
			Destination: &c.MCPEnabled,
			Usage:       "let signed-in learners connect AI assistants that read their progress, read-only",
		},
		&cli.StringFlag{
			Name:        "oidc-client-id",
			Sources:     cli.EnvVars("OIDC_CLIENT_ID"),
			Destination: &c.OIDCClientID,
			Usage:       "client ID from Google or another OpenID Connect provider; lets learners link that account and sign in with it (empty = off)",
		},
		&cli.StringFlag{
			Name:        "oidc-client-secret",
			Sources:     cli.EnvVars("OIDC_CLIENT_SECRET"),
			Destination: &c.OIDCClientSecret,
			Usage:       "client secret that goes with --oidc-client-id",
		},
		&cli.StringFlag{
			Name:        "oidc-issuer",
			Sources:     cli.EnvVars("OIDC_ISSUER"),
			Destination: &c.OIDCIssuer,
			Value:       "https://accounts.google.com",
			Usage:       "OpenID Connect provider the client belongs to",
		},
		&cli.StringFlag{
			Name:        "oidc-name",
			Sources:     cli.EnvVars("OIDC_NAME"),
			Destination: &c.OIDCName,
			Usage:       "provider name on the sign-in button (default: Google, or the issuer's host)",
		},
		&cli.StringFlag{
			Name:        "public-url",
			Sources:     cli.EnvVars("PUBLIC_URL"),
			Destination: &c.PublicURL,
			Usage:       "address learners reach the server at, such as https://nihongo.example.com; with --mcp-enabled it lets AI apps such as Claude and ChatGPT sign in with OAuth, and --oidc-client-id needs it",
		},
		&cli.StringFlag{
			Name:        "mcp-oauth-client-hosts",
			Sources:     cli.EnvVars("MCP_OAUTH_CLIENT_HOSTS"),
			Destination: &c.OAuthClientHosts,
			Value:       strings.Join(webapp.DefaultOAuthClientHosts, ","),
			Usage:       "comma-separated hosts whose AI apps may sign in with OAuth, matched against the host of the app's client ID URL; * allows any",
		},
		&cli.StringFlag{
			Name:        "db-path",
			Sources:     cli.EnvVars("DB_PATH"),
			Destination: &c.DBPath,
			Value:       "./tmp/nihon-go.db",
			Usage:       "path to the SQLite progress database (\":memory:\" for a disposable run)",
		},
		DailyLimitFlag(domain.AIReading, &c.dailyReading),
		DailyLimitFlag(domain.AIPronounce, &c.dailyPronounce),
		DailyLimitFlag(domain.AILive, &c.dailyLive),
		DailyLimitFlag(domain.AIExplain, &c.dailyExplain),
		DailyLimitFlag(domain.AIMnemonic, &c.dailyMnemonic),
		DailyLimitFlag(domain.AIRolePlay, &c.dailyRolePlay),
		DailyLimitFlag(domain.AIStory, &c.dailyStory),
	}
}

// DailyLimitFlag sets how many calls of feature each learner may make a day.
func DailyLimitFlag(feature domain.AIFeature, limit *int) cli.Flag {
	var name, usage string
	switch feature {
	case domain.AIReading:
		name, usage = "gemini-daily-reading", "reading questions each learner may ask per local day (0 = off)"
	case domain.AIPronounce:
		name, usage = "gemini-daily-pronounce", "pronunciation scorings each learner may request per local day (0 = off)"
	case domain.AILive:
		name, usage = "gemini-daily-live", "voice chat sessions each learner may start per local day; the admin is exempt (0 = off for everyone)"
	case domain.AIExplain:
		name, usage = "gemini-daily-explain", "wrong-answer explanations each learner may request per local day (0 = off)"
	case domain.AIMnemonic:
		name, usage = "gemini-daily-mnemonic", "weak-word memory aids each learner may request per local day (0 = off)"
	case domain.AIRolePlay:
		name, usage = "gemini-daily-role-play", "role-play partner replies each learner may get per local day (0 = off)"
	case domain.AIStory:
		name, usage = "gemini-daily-story", "drafts of short texts each learner may have written per local day, up to two a text (0 = off)"
	}
	return &cli.IntFlag{
		Name:        name,
		Sources:     cli.EnvVars(strings.ToUpper(strings.ReplaceAll(name, "-", "_"))),
		Destination: limit,
		Value:       domain.DefaultAIDailyLimit(feature),
		Usage:       usage,
	}
}

// DevFlags turn on local development with a login code for one account.
func DevFlags(enabled *bool, userID *int64) []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:        "dev-mode",
			Sources:     cli.EnvVars("DEV_MODE"),
			Destination: enabled,
			Usage:       "enable local development settings and issue a login code",
		},
		&cli.Int64Flag{
			Name:        "dev-user-id",
			Sources:     cli.EnvVars("DEV_USER_ID"),
			Destination: userID,
			Usage:       "user ID for the dev login code (default 0)",
		},
	}
}
