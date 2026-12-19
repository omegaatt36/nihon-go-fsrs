// Package core_test keeps the packages under core/ free of the Japanese app,
// so they can move to their own module as docs/upstream.md plans.
package core_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/omegaatt36/nihon-go-fsrs"

// allowedThirdParty are the only modules outside the standard library that a
// core package may import.
var allowedThirdParty = []string{
	"github.com/open-spaced-repetition/go-fsrs/v4",
}

func TestCoreImportsOnlyCore(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			imp, _ := strconv.Unquote(spec.Path.Value)
			if !coreMayImport(imp) {
				t.Errorf("%s imports %s; core packages may import only the standard library, go-fsrs and other core packages", path, imp)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func coreMayImport(path string) bool {
	if strings.HasPrefix(path, module+"/") {
		return strings.HasPrefix(path, module+"/core/")
	}
	first, _, _ := strings.Cut(path, "/")
	if !strings.Contains(first, ".") {
		return true
	}
	for _, allowed := range allowedThirdParty {
		if path == allowed || strings.HasPrefix(path, allowed+"/") {
			return true
		}
	}
	return false
}
