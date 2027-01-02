package server

import (
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/bootstrap"
	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
)

type Config struct {
	hosting.Config

	DataDir       string
	AudioDir      string
	CoursesDir    string
	BotToken      string
	CoursesUserID int64
}

func (c *Config) Flags() []cli.Flag {
	settings := slices.Concat(
		c.Settings(":7003", "./tmp/nihon-go.db"),
		c.AgentSettings(),
		c.AISettings(ai.Reading, ai.Pronounce, ai.Live, ai.Explain, ai.Mnemonic, ai.RolePlay, ai.Story),
	)
	text := slices.IndexFunc(settings, func(s hosting.Setting) bool { return s.Name == "gemini-text-model" })
	settings[text].Aliases = []string{"gemini-reading-model"}
	settings[text].Env = append(settings[text].Env, "GEMINI_READING_MODEL")
	return append(bootstrap.HostingFlags(settings...),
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
			Name:        "courses-dir",
			Sources:     cli.EnvVars("NIHONGO_COURSES_DIR"),
			Destination: &c.CoursesDir,
			Usage:       "directory of textbook course JSON files to import at startup (off when empty)",
		},
	)
}
