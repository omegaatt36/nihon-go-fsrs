package main

import (
	"os/exec"
	"strings"
	"testing"
)

// Nothing of the Japanese drills may reach a second app through the shared
// packages, or it could not leave them behind.
func TestLinksNoJapaneseDrills(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for pkg := range strings.Lines(string(out)) {
		if strings.HasSuffix(strings.TrimSpace(pkg), "/internal/app/japanese") {
			t.Errorf("the English app links %s", pkg)
		}
	}
}
