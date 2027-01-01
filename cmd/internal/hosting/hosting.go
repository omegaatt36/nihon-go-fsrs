package hosting

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

type Config struct {
	MetricsListen     string
	UIListen          string
	AllowedUserIDs    string
	AdminUserID       string
	LocalUserID       int64
	TrustForwardedFor bool
	TrustedProxies    string
	OIDCClientID      string
	OIDCClientSecret  string
	OIDCIssuer        string
	OIDCName          string
	PublicURL         string
	ReminderEnabled   bool
	MCPEnabled        bool
	OAuthClientHosts  string
	DBPath            string
}

func (c *Config) Flags(listen, dbPath string) []cli.Flag {
	return []cli.Flag{
		bootstrap.MetricsFlag(&c.MetricsListen),
		&cli.StringFlag{
			Name:        "ui-listen",
			Sources:     cli.EnvVars("UI_LISTEN"),
			Destination: &c.UIListen,
			Value:       listen,
			Usage:       "local address the web app binds to",
		},
		&cli.StringFlag{
			Name:        "allowed-user-ids",
			Aliases:     []string{"allowed-telegram-ids"},
			Sources:     cli.EnvVars("ALLOWED_USER_IDS", "ALLOWED_TELEGRAM_IDS"),
			Destination: &c.AllowedUserIDs,
			Usage:       "comma-separated account IDs allowed to sign in, a Telegram ID for a Telegram account; when set, audio clips also need a signed-in session (empty = unrestricted, no limit)",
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
		&cli.Int64Flag{
			Name:        "local-user-id",
			Sources:     cli.EnvVars("LOCAL_USER_ID"),
			Destination: &c.LocalUserID,
			Usage:       "sign every visitor into this account with one tap, no Telegram needed (0 = off); anyone who can reach the server gets in, so bind to localhost or put your own sign-in in front",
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
			Usage:       "address learners reach the server at, such as https://nihongo.example.com; --oidc-client-id needs it, and with --mcp-enabled it lets AI apps such as Claude and ChatGPT sign in with OAuth",
		},
		&cli.StringFlag{
			Name:        "db-path",
			Sources:     cli.EnvVars("DB_PATH"),
			Destination: &c.DBPath,
			Value:       dbPath,
			Usage:       "path to the SQLite progress database (\":memory:\" for a disposable run)",
		},
	}
}

func (c *Config) AdminFlag() cli.Flag {
	return &cli.StringFlag{
		Name:        "admin-user-id",
		Aliases:     []string{"admin-telegram-id"},
		Sources:     cli.EnvVars("ADMIN_USER_ID", "ADMIN_TELEGRAM_ID"),
		Destination: &c.AdminUserID,
		Usage:       "account given access to the admin endpoints (empty = admin feature disabled)",
	}
}

func (c *Config) Admin() (userID int64, ok bool) {
	userID, ok = webapp.ParseAdminUserID(c.AdminUserID)
	if !ok && strings.TrimSpace(c.AdminUserID) != "" {
		slog.Warn("ignoring invalid ADMIN_USER_ID — admin endpoints stay disabled", "raw", c.AdminUserID)
	}
	return userID, ok
}

func (c *Config) OpenStore(ctx context.Context) (*sqlite.Store, error) {
	store, err := sqlite.Open(ctx, c.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open progress database %s: %w", c.DBPath, err)
	}
	return store, nil
}

type SignIn struct {
	Allowlist *webapp.Allowlist
	Proxies   webapp.Proxies
	External  *webapp.ExternalSignIn
}

func (c *Config) SignIn() (SignIn, error) {
	allowlist := webapp.NewAllowlist(c.AllowedUserIDs)
	if err := allowlist.ValidateLocalUserID(c.LocalUserID); err != nil {
		return SignIn{}, err
	}
	trusted, err := webapp.ParseTrustedProxies(c.TrustedProxies)
	if err != nil {
		return SignIn{}, fmt.Errorf("check TRUSTED_PROXIES: %w", err)
	}
	external, err := webapp.NewExternalSignIn(webapp.OIDCConfig{
		Issuer: c.OIDCIssuer, ClientID: c.OIDCClientID, ClientSecret: c.OIDCClientSecret, Name: c.OIDCName, PublicURL: c.PublicURL,
	})
	if err != nil {
		return SignIn{}, fmt.Errorf("set up OIDC sign-in: %w", err)
	}
	return SignIn{
		Allowlist: allowlist,
		Proxies:   webapp.Proxies{Trusted: trusted, TrustLast: c.TrustForwardedFor},
		External:  external,
	}, nil
}
