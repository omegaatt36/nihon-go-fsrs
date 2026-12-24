// Package sharedflags holds the flags that study apps in different languages
// define alike.
package sharedflags

import (
	"strings"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// DailyLimitFlag sets how many calls of feature each learner may make a day.
func DailyLimitFlag(feature domain.AIFeature, limit *int) cli.Flag {
	var name, usage string
	switch feature {
	case domain.AIReading:
		name, usage = "gemini-daily-reading", "reading questions each learner may ask per local day (0 = off)"
	case domain.AIPronounce:
		name, usage = "gemini-daily-pronounce", "pronunciation scorings each learner may request per local day (0 = off)"
	case domain.AILive:
		name, usage = "gemini-daily-live", "voice chat sessions each learner may start per local day; the admin is exempt (0 = off for everyone)"
	case domain.AIExplain:
		name, usage = "gemini-daily-explain", "wrong-answer explanations each learner may request per local day (0 = off)"
	case domain.AIMnemonic:
		name, usage = "gemini-daily-mnemonic", "weak-word memory aids each learner may request per local day (0 = off)"
	case domain.AIRolePlay:
		name, usage = "gemini-daily-role-play", "role-play partner replies each learner may get per local day (0 = off)"
	case domain.AIStory:
		name, usage = "gemini-daily-story", "drafts of short texts each learner may have written per local day, up to two a text (0 = off)"
	}
	return &cli.IntFlag{
		Name:        name,
		Sources:     cli.EnvVars(strings.ToUpper(strings.ReplaceAll(name, "-", "_"))),
		Destination: limit,
		Value:       domain.DefaultAIDailyLimit(feature),
		Usage:       usage,
	}
}

// DevFlags turn on local development with a login code for one account.
func DevFlags(enabled *bool, userID *int64) []cli.Flag {
	return []cli.Flag{
		&cli.BoolFlag{
			Name:        "dev-mode",
			Sources:     cli.EnvVars("DEV_MODE"),
			Destination: enabled,
			Usage:       "enable local development settings and issue a login code",
		},
		&cli.Int64Flag{
			Name:        "dev-user-id",
			Sources:     cli.EnvVars("DEV_USER_ID"),
			Destination: userID,
			Usage:       "user ID for the dev login code (default 0)",
		},
	}
}
