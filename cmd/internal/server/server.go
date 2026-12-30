package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/onyomi"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

type Setup struct {
	Store   *sqlite.Store
	Catalog *domain.Catalog
	Params  webapp.Params
}

func (c *Config) Setup(ctx context.Context) (*Setup, error) {
	signIn, err := c.SignIn()
	if err != nil {
		return nil, err
	}
	loaded, err := datapack.LoadWithAudio(c.DataDir, c.AudioDir)
	if err != nil {
		return nil, fmt.Errorf("load data pack: %w", err)
	}
	datapack.LogAudioAudit(datapack.AuditAudio(loaded.Catalog, c.AudioDir))
	quizzes := jpquiz.BuildQuizzes(loaded.Catalog)

	store, err := c.OpenStore(ctx)
	if err != nil {
		return nil, err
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
	return &Setup{Store: store, Catalog: loaded.Catalog, Params: webapp.Params{
		Language:             domain.Japanese,
		LanguageParts:        japanese.Parts(japaneseOptions(loaded, quizzes, store)),
		Drills:               domain.JapaneseDrills,
		Scheduler:            practice.NewScheduler(store, jpquiz.Policy()),
		SessionRepo:          store,
		Proxies:              signIn.Proxies,
		BotToken:             c.BotToken,
		Allowlist:            signIn.Allowlist,
		External:             signIn.External,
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

func japaneseOptions(loaded *datapack.Loaded, quizzes jpquiz.Quizzes, store *sqlite.Store) japanese.Options {
	return japanese.Options{
		Catalog:        loaded.Catalog,
		Quizzes:        quizzes,
		Mnemonics:      store,
		OwnTexts:       store,
		OnyomiGuesses:  onyomi.NewGuesses(store),
		ReadingSources: loaded.ReadingSources,
	}
}

func (c *Config) aiLimits() map[ai.Feature]int {
	return map[ai.Feature]int{
		ai.Reading:   c.dailyReading,
		ai.Pronounce: c.dailyPronounce,
		ai.Live:      c.dailyLive,
		ai.Explain:   c.dailyExplain,
		ai.Mnemonic:  c.dailyMnemonic,
		ai.RolePlay:  c.dailyRolePlay,
		ai.Story:     c.dailyStory,
	}
}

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
	grants, err := oauth.New(store, tokens, resource, webapp.AgentScopes)
	if err != nil {
		return nil, nil, fmt.Errorf("set up oauth: %w", err)
	}
	return tokens, grants, nil
}
