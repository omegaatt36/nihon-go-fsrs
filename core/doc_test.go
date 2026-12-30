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

var allowedThirdParty = []string{
	"github.com/open-spaced-repetition/go-fsrs/v4",
}

const sqliteDriver = "modernc.org/sqlite"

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
			if !coreMayImport(imp) && (imp != sqliteDriver || filepath.Dir(path) != "sqlite") && !webTestMayImport(path, imp) {
				t.Errorf("%s imports %s; core packages may import only the standard library, go-fsrs and other core packages, core/sqlite its driver, and the tests of core/webapp the Japanese app", path, imp)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func webTestMayImport(path, imp string) bool {
	return filepath.Dir(path) == "webapp" && strings.HasSuffix(path, "_test.go") && strings.HasPrefix(imp, module+"/internal/")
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
