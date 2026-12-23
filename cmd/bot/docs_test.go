package main

import (
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestFlagsDocumented(t *testing.T) {
	for _, page := range []string{"../../docs/configuration.md", "../../docs/zh-TW/configuration.md"} {
		testutil.AssertFlagsDocumented(t, page, flags())
	}
}

func TestSetupExamples(t *testing.T) {
	for _, page := range []string{
		"../../README.md",
		"../../docs/getting-started.md", "../../docs/zh-TW/getting-started.md",
		"../../docs/self-hosting.md", "../../docs/zh-TW/self-hosting.md",
		"../../docs/troubleshooting.md", "../../docs/zh-TW/troubleshooting.md",
	} {
		// The Go runtime reads TZ, and Docker Compose reads the version.
		testutil.AssertSetupExamples(t, page, flags(), "TZ", "NIHON_GO_VERSION")
	}
}
