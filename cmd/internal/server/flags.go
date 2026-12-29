package server

import (
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/cmd/internal/sharedflags"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type Config struct {
	hosting.Config

	DataDir          string
	AudioDir         string
	GeminiLiveModel  string
	GeminiTextModel  string
	CoursesDir       string
	MCPEnabled       bool
	OAuthClientHosts string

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
	return append(c.Config.Flags(":7003", "./tmp/nihon-go.db"),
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
		&cli.BoolFlag{
			Name:        "mcp-enabled",
			Sources:     cli.EnvVars("MCP_ENABLED"),
			Destination: &c.MCPEnabled,
			Usage:       "let signed-in learners connect AI assistants that read their progress, read-only",
		},
		&cli.StringFlag{
			Name:        "mcp-oauth-client-hosts",
			Sources:     cli.EnvVars("MCP_OAUTH_CLIENT_HOSTS"),
			Destination: &c.OAuthClientHosts,
			Value:       strings.Join(webapp.DefaultOAuthClientHosts, ","),
			Usage:       "comma-separated hosts whose AI apps may sign in with OAuth, matched against the host of the app's client ID URL; * allows any",
		},
		sharedflags.DailyLimitFlag(domain.AIReading, &c.dailyReading),
		sharedflags.DailyLimitFlag(domain.AIPronounce, &c.dailyPronounce),
		sharedflags.DailyLimitFlag(domain.AILive, &c.dailyLive),
		sharedflags.DailyLimitFlag(domain.AIExplain, &c.dailyExplain),
		sharedflags.DailyLimitFlag(domain.AIMnemonic, &c.dailyMnemonic),
		sharedflags.DailyLimitFlag(domain.AIRolePlay, &c.dailyRolePlay),
		sharedflags.DailyLimitFlag(domain.AIStory, &c.dailyStory),
	)
}
