// Package server holds the settings and wiring that cmd/bot and cmd/web share.
package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// Setup is what both binaries build the same way.
type Setup struct {
	// Store is open; the caller closes it.
	Store *sqlite.Store
	// Params serve the web app. Each binary adds how its learners sign in and
	// the features only it has.
	Params webapp.Params
}

// Setup loads the data pack, opens the database and wires the web app to both.
func (c *Config) Setup(ctx context.Context) (*Setup, error) {
	allowlist := webapp.NewAllowlist(c.AllowedUserIDs)
	if err := allowlist.ValidateLocalUserID(c.LocalUserID); err != nil {
		return nil, err
	}
	trusted, err := webapp.ParseTrustedProxies(c.TrustedProxies)
	if err != nil {
		return nil, fmt.Errorf("check TRUSTED_PROXIES: %w", err)
	}
	external, err := webapp.NewExternalSignIn(webapp.OIDCConfig{
		Issuer: c.OIDCIssuer, ClientID: c.OIDCClientID, ClientSecret: c.OIDCClientSecret, Name: c.OIDCName, PublicURL: c.PublicURL,
	})
	if err != nil {
		return nil, fmt.Errorf("set up OIDC sign-in: %w", err)
	}
	loaded, err := datapack.LoadWithAudio(c.DataDir, c.AudioDir)
	if err != nil {
		return nil, fmt.Errorf("load data pack: %w", err)
	}
	datapack.LogAudioAudit(datapack.AuditAudio(loaded.Catalog, c.AudioDir))
	quizzes := practice.BuildQuizzes(loaded.Catalog)

	store, err := sqlite.Open(ctx, c.DBPath)
	if err != nil {
		return nil, fmt.Errorf("open progress database %s: %w", c.DBPath, err)
	}
	assistant, err := ai.New(ai.Options{
		APIKey: c.GeminiAPIKey, TextModel: c.GeminiTextModel, LiveModel: c.GeminiLiveModel, Usage: store, DailyLimits: c.aiLimits(),
	})
	if err != nil {
		_ = store.Close()
		return nil, fmt.Errorf("set up AI features: %w", err)
	}
	tokens, grants, err := c.agentAccess(store)
	if err != nil {
		_ = store.Close()
		return nil, err
	}
	return &Setup{Store: store, Params: webapp.Params{
		LanguageParts:        japanese.Parts(japaneseOptions(loaded, quizzes, store)),
		Drills:               domain.JapaneseDrills,
		Scheduler:            practice.NewScheduler(store),
		SessionRepo:          store,
		Proxies:              webapp.Proxies{Trusted: trusted, TrustLast: c.TrustForwardedFor},
		BotToken:             c.BotToken,
		Allowlist:            allowlist,
		External:             external,
		Identities:           store,
		LocalUserID:          c.LocalUserID,
		AudioDir:             c.AudioDir,
		AI:                   assistant,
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
		DataPackFiles:        loaded.Files,
		DataPackAttribution:  loaded.Attribution,
		AudioPackFiles:       loaded.AudioFiles,
		AudioPackAttribution: loaded.AudioAttribution,
		AudioPackClips:       loaded.AudioPackClips,
		AccessTokens:         tokens,
		OAuth:                grants,
		PublicURL:            c.PublicURL,
		OAuthClientHosts:     strings.Split(c.OAuthClientHosts, ","),
	}}, nil
}

func japaneseOptions(loaded *datapack.Loaded, quizzes practice.Quizzes, store *sqlite.Store) japanese.Options {
	return japanese.Options{
		Quizzes:        quizzes,
		Mnemonics:      store,
		OwnTexts:       store,
		OnyomiGuesses:  store,
		ReadingSources: loaded.ReadingSources,
	}
}

func (c *Config) aiLimits() map[domain.AIFeature]int {
	return map[domain.AIFeature]int{
		domain.AIReading:   c.dailyReading,
		domain.AIPronounce: c.dailyPronounce,
		domain.AILive:      c.dailyLive,
		domain.AIExplain:   c.dailyExplain,
		domain.AIMnemonic:  c.dailyMnemonic,
		domain.AIRolePlay:  c.dailyRolePlay,
		domain.AIStory:     c.dailyStory,
	}
}

// agentAccess builds what lets AI assistants read progress: personal tokens
// with MCP_ENABLED, and OAuth too once the server has a public address.
func (c *Config) agentAccess(store *sqlite.Store) (*accesstoken.Service, *oauth.Service, error) {
	if !c.MCPEnabled {
		return nil, nil, nil
	}
	tokens, err := accesstoken.New(store)
	if err != nil {
		return nil, nil, fmt.Errorf("set up access tokens: %w", err)
	}
	if c.PublicURL == "" {
		return tokens, nil, nil
	}
	resource, err := webapp.MCPResource(c.PublicURL)
	if err != nil {
		return nil, nil, fmt.Errorf("check PUBLIC_URL: %w", err)
	}
	grants, err := oauth.New(store, tokens, resource)
	if err != nil {
		return nil, nil, fmt.Errorf("set up oauth: %w", err)
	}
	return tokens, grants, nil
}
