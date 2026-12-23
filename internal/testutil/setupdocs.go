package testutil

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

var (
	codeBlock   = regexp.MustCompile("(?ms)^```\\w*\n(.*?)^```$")
	envSetting  = regexp.MustCompile(`\b([A-Z][A-Z0-9_]+)(?:=|: )`)
	pinnedImage = regexp.MustCompile(`ghcr\.io/omegaatt36/nihon-go-fsrs:v\d\S*`)
)

// AssertSetupExamples fails for every environment variable that a code block of
// the Markdown page sets and no flag reads. A server ignores such a variable
// without a word, and an ignored allowlist lets everyone in. It also fails for
// an image with a fixed version, which goes stale and then reads other
// variables than the page describes. extra names variables that are not flags.
func AssertSetupExamples(t testing.TB, docPath string, flags []cli.Flag, extra ...string) {
	t.Helper()
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	known := slices.Clone(extra)
	for _, f := range flags {
		if doc, ok := f.(cli.DocGenerationFlag); ok {
			known = append(known, doc.GetEnvVars()...)
		}
	}
	for _, block := range codeBlock.FindAllStringSubmatch(string(raw), -1) {
		for line := range strings.SplitSeq(block[1], "\n") {
			if image := pinnedImage.FindString(line); image != "" {
				t.Errorf("%s pins %s, which goes stale", docPath, image)
			}
			for _, setting := range envSetting.FindAllStringSubmatch(line, -1) {
				if !slices.Contains(known, setting[1]) {
					t.Errorf("%s sets %s, which no flag reads: %s", docPath, setting[1], strings.TrimSpace(line))
				}
			}
		}
	}
}
