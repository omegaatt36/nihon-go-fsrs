package internal_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	maxWhyComments = 39
	maxWhyPerFile  = 4
	maxWhyLines    = 3
)

var (
	generatedHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)
	skipDirNames    = map[string]bool{
		".git":         true,
		"tmp":          true,
		"build":        true,
		"node_modules": true,
		"frontend":     true,
		"site":         true,
		"docs":         true,
	}
	skipRelPaths = map[string]bool{
		"internal/app/webapp/frontend":        true,
		"internal/repository/sqlite/sqlitedb": true,
	}
)

func isDirectiveComment(text string) bool {
	return strings.HasPrefix(text, "//go:") ||
		strings.HasPrefix(text, "//nolint") ||
		strings.HasPrefix(text, "// Code generated ") ||
		strings.HasPrefix(text, "//line ") ||
		strings.HasPrefix(text, "//export ") ||
		strings.HasPrefix(text, "//extern ")
}

func TestCodeComments(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		t.Fatalf("expected repo root with go.mod at %s: %v", root, err)
	}

	totalWhy := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if skipDirNames[d.Name()] || skipRelPaths[rel] {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(rel, ".go") {
			return nil
		}

		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			t.Errorf("%s: parse error: %v", rel, err)
			return nil
		}
		if len(file.Comments) > 0 && len(file.Comments[0].List) > 0 && generatedHeader.MatchString(file.Comments[0].List[0].Text) {
			return nil
		}

		isTest := strings.HasSuffix(rel, "_test.go")
		fileWhy := 0
		for _, cg := range file.Comments {
			allDirective := true
			hasDirective := false
			for _, c := range cg.List {
				if isDirectiveComment(c.Text) {
					hasDirective = true
				} else {
					allDirective = false
				}
			}
			if allDirective {
				continue
			}

			line := fset.Position(cg.Pos()).Line
			if hasDirective {
				t.Errorf("%s:%d: do not mix directives with non-directive comments", rel, line)
				continue
			}
			if isTest {
				t.Errorf("%s:%d: tests must not carry non-directive comments; express intent in test names and failure messages", rel, line)
				continue
			}

			first := cg.List[0].Text
			if strings.HasPrefix(first, "/*") {
				t.Errorf("%s:%d: block comments are forbidden in Go; use `// why: <reason>`", rel, line)
				continue
			}
			reason, ok := strings.CutPrefix(first, "// why: ")
			if !ok || strings.TrimSpace(reason) == "" {
				t.Errorf("%s:%d: non-directive comment must start with `// why: <reason>` (got %q)", rel, line, first)
				continue
			}
			if len(cg.List) > maxWhyLines {
				t.Errorf("%s:%d: why-comment has %d lines; maximum is %d", rel, line, len(cg.List), maxWhyLines)
				continue
			}
			valid := true
			for _, c := range cg.List[1:] {
				if strings.HasPrefix(c.Text, "/*") {
					t.Errorf("%s:%d: block comments are forbidden in Go; use `// ` continuation lines", rel, fset.Position(c.Pos()).Line)
					valid = false
					continue
				}
				if strings.HasPrefix(c.Text, "// why:") {
					t.Errorf("%s:%d: split separate why-comments with a blank line", rel, fset.Position(c.Pos()).Line)
					valid = false
					continue
				}
				cont, ok := strings.CutPrefix(c.Text, "// ")
				if !ok || strings.TrimSpace(cont) == "" {
					t.Errorf("%s:%d: why-comment continuation line must start with `// ` and have text", rel, fset.Position(c.Pos()).Line)
					valid = false
				}
			}
			if valid {
				fileWhy++
				totalWhy++
			}
		}
		if fileWhy > maxWhyPerFile {
			t.Errorf("%s: has %d why-comments; maximum per file is %d", rel, fileWhy, maxWhyPerFile)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if totalWhy > maxWhyComments {
		t.Errorf("repo has %d Go why-comments, exceeding ratchet ceiling %d; remove a comment or justify raising maxWhyComments", totalWhy, maxWhyComments)
	}
}
