package sharedflags

import "github.com/urfave/cli/v3"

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
