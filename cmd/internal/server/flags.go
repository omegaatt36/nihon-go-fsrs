package server

import (
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/sharedflags"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
)

type Config struct {
	hosting.Config

	DataDir         string
	AudioDir        string
	GeminiLiveModel string
	GeminiTextModel string
	CoursesDir      string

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

func (c *Config) Flags() []cli.Flag {
	return append(slices.Concat(c.Config.Flags(":7003", "./tmp/nihon-go.db"), c.AgentFlags()),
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
		&cli.StringFlag{
			Name:        "courses-dir",
			Sources:     cli.EnvVars("NIHONGO_COURSES_DIR"),
			Destination: &c.CoursesDir,
			Usage:       "directory of textbook course JSON files to import at startup (off when empty)",
		},
		sharedflags.DailyLimitFlag(ai.Reading, &c.dailyReading),
		sharedflags.DailyLimitFlag(ai.Pronounce, &c.dailyPronounce),
		sharedflags.DailyLimitFlag(ai.Live, &c.dailyLive),
		sharedflags.DailyLimitFlag(ai.Explain, &c.dailyExplain),
		sharedflags.DailyLimitFlag(ai.Mnemonic, &c.dailyMnemonic),
		sharedflags.DailyLimitFlag(ai.RolePlay, &c.dailyRolePlay),
		sharedflags.DailyLimitFlag(ai.Story, &c.dailyStory),
	)
}
