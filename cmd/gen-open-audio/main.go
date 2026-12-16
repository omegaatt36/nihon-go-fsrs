package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := runCLI(ctx, os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "gen-open-audio: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printRootUsage(stderr)
		return fmt.Errorf("missing subcommand (expected plan, render, or verify)")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "plan":
		return runPlanCLI(ctx, rest, stdout, stderr)
	case "render":
		return runRenderCLI(ctx, rest, stdout, stderr)
	case "verify":
		return runVerifyCLI(ctx, rest, stdout, stderr)
	case "-h", "--help", "help":
		printRootUsage(stdout)
		return nil
	default:
		printRootUsage(stderr)
		return fmt.Errorf("unknown subcommand %q (expected plan, render, or verify)", sub)
	}
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: gen-open-audio <plan|render|verify> [flags]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Subcommands:")
	fmt.Fprintln(w, "  plan    Build a deterministic audio-plan.jsonl from built-in, data-pack, and course content")
	fmt.Fprintln(w, "  render  Synthesize and QC-normalize clips via VOICEVOX Nemo into --audio-dir")
	fmt.Fprintln(w, "  verify  Verify audio-manifest.json, SHA256SUMS, MP3 format, and loudness/peak QC")
}
