package main

import (
	"os/exec"
	"strings"
	"testing"
)

func TestLinksNoJapaneseParts(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").Output()
	if err != nil {
		t.Fatalf("go list -deps: %v", err)
	}
	for pkg := range strings.Lines(string(out)) {
		pkg = strings.TrimSpace(pkg)
		for _, japanese := range []string{"/internal/app/japanese", "/internal/service/jpquiz", "/internal/service/reading", "/kagome/v2/tokenizer"} {
			if strings.HasSuffix(pkg, japanese) {
				t.Errorf("the English app links %s", pkg)
			}
		}
	}
}
