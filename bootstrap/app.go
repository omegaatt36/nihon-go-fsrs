package bootstrap

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/urfave/cli/v3"
)

// App is the entry point shared by every cmd/* binary.
type App struct {
	Flags []cli.Flag
	// Main is the application body. It receives a context cancelled on
	// SIGINT/SIGTERM so long-running servers can shut down gracefully.
	Main func(ctx context.Context, cmd *cli.Command) error
}

// Run executes the command. A non-nil error from Main is fatal.
func (a *App) Run() {
	cmd := &cli.Command{
		Flags:  a.Flags,
		Action: a.wrapMain,
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}

func (a *App) wrapMain(parent context.Context, cmd *cli.Command) error {
	if err := setLocalTimezone(os.Getenv("TZ")); err != nil {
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

	return a.Main(ctx, cmd)
}

// setLocalTimezone pins time.Local to TZ. An empty TZ keeps the zone the Go
// runtime found on the host (UTC in a minimal container), which only matters
// as the default for learners whose browser has not reported a zone.
func setLocalTimezone(name string) error {
	if name == "" {
		return nil
	}
	location, err := time.LoadLocation(name)
	if err != nil {
		return fmt.Errorf("load TZ %q: %w", name, err)
	}
	time.Local = location
	return nil
}
