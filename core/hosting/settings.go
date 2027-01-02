package hosting

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

// Setting is a flag of a server, and the environment variables that set it too. Value is a
// *string, *bool, *int or *int64 that holds the default. AddFlags gives the settings to the
// flag package; another package can read them from here.
type Setting struct {
	Name    string
	Aliases []string
	Env     []string
	Usage   string
	Value   any
}

// Settings are the address, the database, who may sign in and how, with the default address and
// database of the app.
func (c *Config) Settings(listen, dbPath string) []Setting {
	c.UIListen, c.DBPath, c.OIDCIssuer = listen, dbPath, "https://accounts.google.com"
	return []Setting{
		{
			Name: "metrics-listen", Env: []string{"METRICS_LISTEN"}, Value: &c.MetricsListen,
			Usage: "serve Prometheus metrics on a separate address (off when empty)",
		},
		{
			Name: "ui-listen", Env: []string{"UI_LISTEN"}, Value: &c.UIListen,
			Usage: "local address the web app binds to",
		},
		{
			Name: "allowed-user-ids", Aliases: []string{"allowed-telegram-ids"}, Env: []string{"ALLOWED_USER_IDS", "ALLOWED_TELEGRAM_IDS"}, Value: &c.AllowedUserIDs,
			Usage: "comma-separated account IDs allowed to sign in, a Telegram ID for a Telegram account; when set, audio clips also need a signed-in session (empty = unrestricted, no limit)",
		},
		{
			Name: "trust-forwarded-for", Env: []string{"TRUST_FORWARDED_FOR"}, Value: &c.TrustForwardedFor,
			Usage: "take the client address from the last X-Forwarded-For entry; enable only behind exactly one reverse proxy that sets it, else use --trusted-proxies",
		},
		{
			Name: "trusted-proxies", Env: []string{"TRUSTED_PROXIES"}, Value: &c.TrustedProxies,
			Usage: "comma-separated addresses and networks of the reverse proxies in front of the server; the client is the last X-Forwarded-For entry that is not one of them",
		},
		{
			Name: "local-user-id", Env: []string{"LOCAL_USER_ID"}, Value: &c.LocalUserID,
			Usage: "sign every visitor into this account with one tap, no Telegram needed (0 = off); anyone who can reach the server gets in, so bind to localhost or put your own sign-in in front",
		},
		{
			Name: "oidc-client-id", Env: []string{"OIDC_CLIENT_ID"}, Value: &c.OIDCClientID,
			Usage: "client ID from Google or another OpenID Connect provider; lets learners link that account and sign in with it (empty = off)",
		},
		{
			Name: "oidc-client-secret", Env: []string{"OIDC_CLIENT_SECRET"}, Value: &c.OIDCClientSecret,
			Usage: "client secret that goes with --oidc-client-id",
		},
		{
			Name: "oidc-issuer", Env: []string{"OIDC_ISSUER"}, Value: &c.OIDCIssuer,
			Usage: "OpenID Connect provider the client belongs to",
		},
		{
			Name: "oidc-name", Env: []string{"OIDC_NAME"}, Value: &c.OIDCName,
			Usage: "provider name on the sign-in button (default: Google, or the issuer's host)",
		},
		{
			Name: "public-url", Env: []string{"PUBLIC_URL"}, Value: &c.PublicURL,
			Usage: "address learners reach the server at, such as https://nihongo.example.com; --oidc-client-id needs it, and with --mcp-enabled it lets AI apps such as Claude and ChatGPT sign in with OAuth",
		},
		{
			Name: "db-path", Env: []string{"DB_PATH"}, Value: &c.DBPath,
			Usage: "path to the SQLite progress database (\":memory:\" for a disposable run)",
		},
	}
}

// AdminSetting names the account that runs the server.
func (c *Config) AdminSetting() Setting {
	return Setting{
		Name: "admin-user-id", Aliases: []string{"admin-telegram-id"}, Env: []string{"ADMIN_USER_ID", "ADMIN_TELEGRAM_ID"}, Value: &c.AdminUserID,
		Usage: "account given access to the admin endpoints (empty = admin feature disabled)",
	}
}

// JoinRequestSetting lets strangers ask for an account.
func (c *Config) JoinRequestSetting() Setting {
	return Setting{
		Name: "join-requests-enabled", Env: []string{"JOIN_REQUESTS_ENABLED"}, Value: &c.JoinRequests,
		Usage: "let people without an account ask for one with the --oidc-client-id provider; the admin approves each (off by default; needs --allowed-user-ids and --admin-user-id)",
	}
}

// ReminderSetting turns on the daily reminder.
func (c *Config) ReminderSetting() Setting {
	return Setting{
		Name: "reminder-enabled", Env: []string{"REMINDER_ENABLED"}, Value: &c.ReminderEnabled,
		Usage: "enable daily reminders, as browser notifications and over the Telegram bot if there is one; per-user opt-in settings govern who receives reminders (off by default)",
	}
}

// AgentSettings let learners connect AI assistants to their progress.
func (c *Config) AgentSettings() []Setting {
	c.OAuthClientHosts = strings.Join(webapp.DefaultOAuthClientHosts, ",")
	return []Setting{
		{
			Name: "mcp-enabled", Env: []string{"MCP_ENABLED"}, Value: &c.MCPEnabled,
			Usage: "let signed-in learners connect AI assistants that read their progress, read-only",
		},
		{
			Name: "mcp-oauth-client-hosts", Env: []string{"MCP_OAUTH_CLIENT_HOSTS"}, Value: &c.OAuthClientHosts,
			Usage: "comma-separated hosts whose AI apps may sign in with OAuth, matched against the host of the app's client ID URL; * allows any",
		},
	}
}

var dailyLimitUsage = map[ai.Feature]string{
	ai.Reading:   "reading questions each learner may ask per local day (0 = off)",
	ai.Pronounce: "pronunciation scorings each learner may request per local day (0 = off)",
	ai.Live:      "voice chat sessions each learner may start per local day; the admin is exempt (0 = off for everyone)",
	ai.Explain:   "wrong-answer explanations each learner may request per local day (0 = off)",
	ai.Mnemonic:  "weak-word memory aids each learner may request per local day (0 = off)",
	ai.RolePlay:  "role-play partner replies each learner may get per local day (0 = off)",
	ai.Story:     "drafts of short texts each learner may have written per local day, up to two a text (0 = off)",
}

// AISettings are the Gemini key, the models and a daily limit for each feature the app has. A
// feature of core/ai that is not listed stays off.
func (c *Config) AISettings(features ...ai.Feature) []Setting {
	c.GeminiTextModel, c.GeminiLiveModel = "gemini-helium", "gemini-4-live"
	c.dailyLimits = make(map[ai.Feature]*int, len(features))
	settings := []Setting{
		{
			Name: "gemini-api-key", Env: []string{"GEMINI_API_KEY"}, Value: &c.GeminiAPIKey,
			Usage: "Gemini API key for the AI features (empty = AI off); they open to the admin and to accounts on the allowlist",
		},
		{
			Name: "gemini-text-model", Env: []string{"GEMINI_TEXT_MODEL"}, Value: &c.GeminiTextModel,
			Usage: "Gemini text model id used for every AI feature but voice chat itself",
		},
		{
			Name: "gemini-live-model", Env: []string{"GEMINI_LIVE_MODEL"}, Value: &c.GeminiLiveModel,
			Usage: "Gemini Live model id used for voice chat",
		},
	}
	for _, feature := range features {
		limit := ai.DefaultDailyLimit(feature)
		c.dailyLimits[feature] = &limit
		name := "gemini-daily-" + strings.ReplaceAll(string(feature), "_", "-")
		usage := dailyLimitUsage[feature]
		if usage == "" {
			usage = "uses of " + string(feature) + " each learner has per local day (0 = off)"
		}
		settings = append(settings, Setting{
			Name: name, Env: []string{strings.ToUpper(strings.ReplaceAll(name, "-", "_"))}, Value: &limit, Usage: usage,
		})
	}
	return settings
}

// AddFlags puts the settings in fs. A flag wins over an environment variable, which wins over the
// default. An empty variable counts as not set.
func AddFlags(fs *flag.FlagSet, settings []Setting) error {
	var failed error
	for _, s := range settings {
		usage := s.Usage
		if len(s.Env) > 0 {
			usage += " [$" + strings.Join(s.Env, ", $") + "]"
		}
		for _, name := range append([]string{s.Name}, s.Aliases...) {
			switch p := s.Value.(type) {
			case *string:
				fs.StringVar(p, name, *p, usage)
			case *bool:
				fs.BoolVar(p, name, *p, usage)
			case *int:
				fs.IntVar(p, name, *p, usage)
			case *int64:
				fs.Int64Var(p, name, *p, usage)
			default:
				return fmt.Errorf("setting --%s has a value of type %T", s.Name, s.Value)
			}
		}
		if i := slices.IndexFunc(s.Env, func(name string) bool { return os.Getenv(name) != "" }); i >= 0 {
			if err := fs.Set(s.Name, os.Getenv(s.Env[i])); err != nil {
				failed = errors.Join(failed, fmt.Errorf("read %s: %w", s.Env[i], err))
			}
		}
	}
	return failed
}
