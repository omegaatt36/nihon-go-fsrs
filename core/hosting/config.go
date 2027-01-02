// Package hosting runs a study app as a server: its address, who may sign in, daily reminders,
// AI assistants and the AI features. An app adds its language and drills.
package hosting

import (
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

// Config is how a server is reached, who may sign in and what is on. Settings and its
// companions describe the fields as flags. Open starts from them.
type Config struct {
	MetricsListen     string
	UIListen          string
	DBPath            string
	AllowedUserIDs    string
	AdminUserID       string
	LocalUserID       int64
	JoinRequests      bool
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
	GeminiAPIKey      string
	GeminiTextModel   string
	GeminiLiveModel   string

	dailyLimits map[ai.Feature]*int
}

// Admin is the account that runs the server.
func (c *Config) Admin() (userID int64, ok bool) {
	userID, ok = webapp.ParseAdminUserID(c.AdminUserID)
	if !ok && strings.TrimSpace(c.AdminUserID) != "" {
		slog.Warn("ignoring invalid ADMIN_USER_ID — admin endpoints stay disabled", "raw", c.AdminUserID)
	}
	return userID, ok
}

// KeepLocal holds one-tap sign-in to this computer. With a LocalUserID, the web app must listen
// on a loopback address, and without an allowlist only that account and others may sign in.
// Without a LocalUserID it changes nothing.
func (c *Config) KeepLocal(others ...int64) error {
	if c.LocalUserID < 0 {
		return fmt.Errorf("local user ID must be non-negative")
	}
	if c.LocalUserID == 0 {
		return nil
	}
	host, port, err := net.SplitHostPort(c.UIListen)
	if err != nil {
		return fmt.Errorf("parse UI listen address: %w", err)
	}
	if host == "localhost" {
		host = "127.0.0.1"
	}
	if !net.ParseIP(host).IsLoopback() {
		return fmt.Errorf("one-tap sign-in requires a loopback address for --ui-listen")
	}
	c.UIListen = net.JoinHostPort(host, port)
	if strings.TrimSpace(c.AllowedUserIDs) == "" {
		ids := []string{strconv.FormatInt(c.LocalUserID, 10)}
		for _, id := range others {
			ids = append(ids, strconv.FormatInt(id, 10))
		}
		c.AllowedUserIDs = strings.Join(ids, ",")
	}
	return nil
}

type signIn struct {
	allowlist *webapp.Allowlist
	proxies   webapp.Proxies
	external  *webapp.ExternalSignIn
}

func (c *Config) signIn() (signIn, error) {
	allowlist := webapp.NewAllowlist(c.AllowedUserIDs)
	if err := allowlist.ValidateLocalUserID(c.LocalUserID); err != nil {
		return signIn{}, err
	}
	trusted, err := webapp.ParseTrustedProxies(c.TrustedProxies)
	if err != nil {
		return signIn{}, fmt.Errorf("check TRUSTED_PROXIES: %w", err)
	}
	external, err := webapp.NewExternalSignIn(webapp.OIDCConfig{
		Issuer: c.OIDCIssuer, ClientID: c.OIDCClientID, ClientSecret: c.OIDCClientSecret, Name: c.OIDCName, PublicURL: c.PublicURL,
	})
	if err != nil {
		return signIn{}, fmt.Errorf("set up OIDC sign-in: %w", err)
	}
	return signIn{
		allowlist: allowlist,
		proxies:   webapp.Proxies{Trusted: trusted, TrustLast: c.TrustForwardedFor},
		external:  external,
	}, nil
}

var builtInFeatures = []ai.Feature{ai.Reading, ai.Pronounce, ai.Live, ai.Explain, ai.Mnemonic, ai.RolePlay, ai.Story}

func (c *Config) aiLimits() map[ai.Feature]int {
	limits := make(map[ai.Feature]int, len(builtInFeatures))
	for _, feature := range builtInFeatures {
		limits[feature] = 0
	}
	for feature, limit := range c.dailyLimits {
		limits[feature] = *limit
	}
	return limits
}
