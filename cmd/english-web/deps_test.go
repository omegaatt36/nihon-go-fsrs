package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Nothing only Japanese needs, its drills, reading pages and dictionary, may
// reach a second app through the shared packages, or it could not leave them
// behind.
func TestLinksNoJapaneseParts(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for pkg := range strings.Lines(string(out)) {
		pkg = strings.TrimSpace(pkg)
		for _, japanese := range []string{"/internal/app/japanese", "/internal/service/reading", "/kagome/v2/tokenizer"} {
			if strings.HasSuffix(pkg, japanese) {
				t.Errorf("the English app links %s", pkg)
			}
		}
	}
}
