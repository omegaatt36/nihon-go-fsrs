package hosting

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/coordinator"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/core/observability"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/reminder"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

// Host is a server about to run: its store, its accounts and the features Config turned on.
type Host struct {
	Store     *sqlite.Store
	Accounts  *access.Service
	AdminID   int64
	SignInOTP *otp.Store
	// Telegram also delivers the daily reminder, if set before Run.
	Telegram reminder.Sender
	// ReminderLocale is the language of a reminder to a learner who chose none. It defaults to
	// the first learner language of the app.
	ReminderLocale string

	config  *Config
	signIn  signIn
	ai      *ai.Service
	tokens  *accesstoken.Service
	grants  *oauth.Service
	servers []coordinator.Server
}

// Open checks the settings, then opens the store. Close the Host after Run.
func (c *Config) Open(ctx context.Context) (*Host, error) {
	signIn, err := c.signIn()
	if err != nil {
		return nil, err
	}
	store, err := c.openStore(ctx)
	if err != nil {
		return nil, err
	}
	h := &Host{Store: store, SignInOTP: otp.NewStore(store), config: c, signIn: signIn}
	if err := h.setUp(); err != nil {
		return nil, errors.Join(err, store.Close())
	}
	return h, nil
}

func (c *Config) openStore(ctx context.Context) (*sqlite.Store, error) {
	store, err := sqlite.Open(ctx, c.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open progress database %s: %w", c.DBPath, err)
	}
	return store, nil
}

func (h *Host) setUp() error {
	c := h.config
	h.AdminID, _ = c.Admin()
	var err error
	h.Accounts, err = access.New(access.Options{Allowlist: h.signIn.allowlist, Store: h.Store, AdminID: h.AdminID, Requests: c.JoinRequests})
	if err != nil && c.JoinRequests {
		return fmt.Errorf("JOIN_REQUESTS_ENABLED needs ALLOWED_USER_IDS and an ADMIN_USER_ID on that list: %w", err)
	}
	if err != nil {
		return err
	}
	if c.JoinRequests && len(h.signIn.proxies.Trusted) == 0 && !h.signIn.proxies.TrustLast {
		slog.Warn("join requests are on without TRUSTED_PROXIES: behind a reverse proxy every visitor shares one rate limit and the security log names the proxy")
	}
	h.ai, err = ai.New(ai.Options{
		APIKey: c.GeminiAPIKey, TextModel: c.GeminiTextModel, LiveModel: c.GeminiLiveModel, Usage: h.Store, DailyLimits: c.aiLimits(),
	})
	if err != nil {
		return fmt.Errorf("set up AI features: %w", err)
	}
	h.tokens, h.grants, err = c.agentAccess(h.Store)
	return err
}

// Close closes the store.
func (h *Host) Close() error {
	return h.Store.Close()
}

// Params are the web app's, with everything the settings and the store decide. The app adds its
// Language and Drills, and what it wants of LanguageParts, ChoiceDrills, AppName, Mnemonics and
// Mistakes. It can replace the Scheduler, which suits any course.
func (h *Host) Params() webapp.Params {
	return webapp.Params{
		Scheduler:          practice.NewScheduler(h.Store, drill.CoursePolicy()),
		Allowlist:          h.signIn.allowlist,
		Access:             h.Accounts,
		AdminUserID:        h.AdminID,
		SessionRepo:        h.Store,
		Proxies:            h.signIn.proxies,
		External:           h.signIn.external,
		Identities:         h.Store,
		OTP:                h.SignInOTP,
		LocalUserID:        h.config.LocalUserID,
		PublicURL:          h.config.PublicURL,
		LearnerPreferences: h.Store,
		LiveSessions:       h.Store,
		MissionHistory:     h.Store,
		LiveReviews:        h.Store,
		Courses:            h.Store,
		Corrections:        h.Store,
		CardSuggestions:    h.Store,
		LessonChecks:       h.Store,
		Milestones:         h.Store,
		AI:                 h.ai,
		AccessTokens:       h.tokens,
		OAuth:              h.grants,
		OAuthClientHosts:   h.config.oauthHosts(),
	}
}

// Register adds a server of the app's own to those Run starts.
func (h *Host) Register(server coordinator.Server) {
	h.servers = append(h.servers, server)
}

// Run serves the web app, with metrics and reminders if they are on, until ctx ends.
func (h *Host) Run(ctx context.Context, params webapp.Params) error {
	servers := coordinator.New()
	params.Metrics = observability.Register(servers, h.config.MetricsListen)
	reminders, err := h.reminders(ctx, &params)
	if err != nil {
		return err
	}
	web, err := webapp.NewServer(h.config.UIListen, params)
	if err != nil {
		return err
	}
	servers.Register(web)
	for _, server := range h.servers {
		servers.Register(server)
	}
	if reminders != nil {
		reminders.Dues = web
		servers.Register(reminder.NewServer(reminders))
	}
	return servers.Run(ctx)
}
