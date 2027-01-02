package server

import (
	"context"
	"fmt"

	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/onyomi"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

type Setup struct {
	*hosting.Host
	Catalog *domain.Catalog
	Params  webapp.Params
}

func (c *Config) Setup(ctx context.Context) (*Setup, error) {
	loaded, err := datapack.LoadWithAudio(c.DataDir, c.AudioDir)
	if err != nil {
		return nil, fmt.Errorf("load data pack: %w", err)
	}
	datapack.LogAudioAudit(datapack.AuditAudio(loaded.Catalog, c.AudioDir))
	quizzes := jpquiz.BuildQuizzes(loaded.Catalog)

	host, err := c.Open(ctx)
	if err != nil {
		return nil, err
	}
	params := host.Params()
	params.Language = domain.Japanese
	params.LanguageParts = japanese.Parts(japaneseOptions(loaded, quizzes, host.Store))
	params.Drills = domain.JapaneseDrills
	params.Scheduler = practice.NewScheduler(host.Store, jpquiz.Policy())
	params.BotToken = c.BotToken
	params.AudioDir = c.AudioDir
	params.Mistakes = host.Store
	params.DataPackFiles, params.DataPackAttribution = loaded.Files, loaded.Attribution
	params.AudioPackFiles, params.AudioPackAttribution = loaded.AudioFiles, loaded.AudioAttribution
	params.AudioPackClips = loaded.AudioPackClips
	return &Setup{Host: host, Catalog: loaded.Catalog, Params: params}, nil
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
