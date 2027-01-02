package bootstrap

import (
	"context"
	"fmt"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
)

func HostingFlags(settings ...hosting.Setting) []cli.Flag {
	flags := make([]cli.Flag, 0, len(settings))
	for _, s := range settings {
		env := cli.EnvVars(s.Env...)
		switch p := s.Value.(type) {
		case *string:
			flags = append(flags, &cli.StringFlag{Name: s.Name, Aliases: s.Aliases, Sources: env, Destination: p, Value: *p, Usage: s.Usage})
		case *bool:
			flags = append(flags, &cli.BoolFlag{Name: s.Name, Aliases: s.Aliases, Sources: env, Destination: p, Value: *p, Usage: s.Usage})
		case *int:
			flags = append(flags, &cli.IntFlag{Name: s.Name, Aliases: s.Aliases, Sources: env, Destination: p, Value: *p, Usage: s.Usage})
		case *int64:
			flags = append(flags, &cli.Int64Flag{Name: s.Name, Aliases: s.Aliases, Sources: env, Destination: p, Value: *p, Usage: s.Usage})
		default:
			panic(fmt.Sprintf("setting --%s has a value of type %T", s.Name, s.Value))
		}
	}
	return flags
}

func SignInCodeCommand(config *hosting.Config) *cli.Command {
	var userID int64
	return &cli.Command{
		Name:  "sign-in-code",
		Usage: "print a one-time code that signs a browser in to this server, which may be running",
		Flags: []cli.Flag{
			&cli.Int64Flag{
				Name:        "user-id",
				Destination: &userID,
				Usage:       "account to sign in to (default: the admin, the local account, or the only account there is)",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return config.SignInCode(ctx, userID, cmd.Root().Writer)
		},
	}
}
