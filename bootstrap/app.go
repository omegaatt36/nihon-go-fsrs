package bootstrap

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type App struct {
	Flags    []cli.Flag
	Main     cli.ActionFunc
	Commands []*cli.Command
}

func (a *App) Run() {
	cmd := &cli.Command{
		Flags:    a.Flags,
		Action:   wrap(a.Main),
		Commands: a.Commands,
	}
	for _, sub := range cmd.Commands {
		sub.Action = wrap(sub.Action)
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func wrap(main cli.ActionFunc) cli.ActionFunc {
	return func(parent context.Context, cmd *cli.Command) error {
		if err := setLocalTimezone(os.Getenv("TZ"), "/etc/localtime"); err != nil {
			return err
		}
		ctx, cancel := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
		defer cancel()

		defer func() {
			if r := recover(); r != nil {
				log.Println("recovered:", r)
				debug.PrintStack()
			}
		}()

		return main(ctx, cmd)
	}
}

func setLocalTimezone(name, localtimePath string) error {
	if name == "" {
		time.Local = hostTimezone(localtimePath)
		return nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return fmt.Errorf("load TZ %q: %w", name, err)
	}
	time.Local = location
	return nil
}

func hostTimezone(localtimePath string) *time.Location {
	target, err := filepath.EvalSymlinks(localtimePath)
	if err != nil {
		return time.UTC
	}
	_, name, ok := strings.Cut(filepath.ToSlash(target), "/zoneinfo/")
	if !ok {
		return time.UTC
	}
	location, err := domain.ParseTimezone(name)
	if err != nil {
		return time.UTC
	}
	return location
}

func MetricsFlag(addr *string) cli.Flag {
	return &cli.StringFlag{
		Name:        "metrics-listen",
		Sources:     cli.EnvVars("METRICS_LISTEN"),
		Destination: addr,
		Usage:       "serve Prometheus metrics on a separate address (off when empty)",
	}
}
