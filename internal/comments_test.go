package internal_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	directives      = []*regexp.Regexp{
		generatedHeader,
		regexp.MustCompile(`^//go:(embed|generate|linkname|debug|wasmimport|wasmexport) \S`),
		regexp.MustCompile(`^//go:(noinline|nosplit|norace|noescape|uintptrescapes|fix inline)$`),
		regexp.MustCompile(`^//nolint:[a-z0-9_-]+(,[a-z0-9_-]+)*( // \S.{0,79})?$`),
		regexp.MustCompile(`^//line \S+:\d+(:\d+)?$`),
		regexp.MustCompile(`^//export [\p{L}_][\p{L}\p{N}_]*$`),
	}
)

func isDirectiveComment(text string) bool {
	if constraint.IsGoBuild(text) {
		_, err := constraint.Parse(text)
		return err == nil
	}
	return slices.ContainsFunc(directives, func(re *regexp.Regexp) bool { return re.MatchString(text) })
}

func checkComments(rel string, src []byte) (problems []string, why int) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		return []string{fmt.Sprintf("%s: parse error: %v", rel, err)}, 0
	}
	if len(file.Comments) > 0 && generatedHeader.MatchString(file.Comments[0].List[0].Text) {
		return nil, 0
	}
	report := func(pos token.Pos, format string, args ...any) {
		problems = append(problems, fmt.Sprintf("%s:%d: ", rel, fset.Position(pos).Line)+fmt.Sprintf(format, args...))
	}

	isTest := strings.HasSuffix(rel, "_test.go")
	for _, cg := range file.Comments {
		directiveCount := 0
		for _, c := range cg.List {
			if isDirectiveComment(c.Text) {
				directiveCount++
			}
		}
		if directiveCount == len(cg.List) {
			continue
		}
		first := cg.List[0].Text
		switch {
		case directiveCount > 0:
			report(cg.Pos(), "do not mix directives with non-directive comments")
		case isTest:
			report(cg.Pos(), "tests must not carry non-directive comments; express intent in test names and failure messages")
		case strings.HasPrefix(first, "/*"):
			report(cg.Pos(), "block comments are forbidden in Go; use `// why: <reason>`")
		case strings.HasPrefix(first, "// why:"):
			if checkWhy(cg, report) {
				why++
			}
		default:
			report(cg.Pos(), "non-directive comment must start with `// why: <reason>` (got %q)", first)
		}
	}
	if why > maxWhyPerFile {
		problems = append(problems, fmt.Sprintf("%s: has %d why-comments; maximum per file is %d", rel, why, maxWhyPerFile))
	}
	return problems, why
}

func checkWhy(cg *ast.CommentGroup, report func(pos token.Pos, format string, args ...any)) bool {
	reason, ok := strings.CutPrefix(cg.List[0].Text, "// why: ")
	if !ok || strings.TrimSpace(reason) == "" {
		report(cg.Pos(), "non-directive comment must start with `// why: <reason>` (got %q)", cg.List[0].Text)
		return false
	}
	if len(cg.List) > maxWhyLines {
		report(cg.Pos(), "why-comment has %d lines; maximum is %d", len(cg.List), maxWhyLines)
		return false
	}
	valid := true
	for _, c := range cg.List[1:] {
		text, ok := strings.CutPrefix(c.Text, "// ")
		switch {
		case strings.HasPrefix(c.Text, "/*"):
			report(c.Pos(), "block comments are forbidden in Go; use `// ` continuation lines")
		case strings.HasPrefix(c.Text, "// why:"):
			report(c.Pos(), "split separate why-comments with a blank line")
		case !ok || strings.TrimSpace(text) == "":
			report(c.Pos(), "why-comment continuation line must start with `// ` and have text")
		default:
			continue
		}
		valid = false
	}
	return valid
}

func goSources(t *testing.T, root string) []string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(root, ".git")); errors.Is(err, fs.ErrNotExist) {
		t.Skip("needs a git checkout to list the source files")
	}
	cmd := exec.CommandContext(t.Context(), "git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--deduplicate", "--", "*.go")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("list the source files with git: %v", err)
	}
	files := strings.FieldsFunc(string(out), func(r rune) bool { return r == 0 })
	if len(files) == 0 {
		t.Fatal("git lists no Go files")
	}
	return files
}

func TestCodeComments(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	totalWhy := 0
	for _, rel := range goSources(t, root) {
		src, err := os.ReadFile(filepath.Join(root, rel))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		problems, why := checkComments(rel, src)
		for _, p := range problems {
			t.Error(p)
		}
		totalWhy += why
	}
	if totalWhy > maxWhyComments {
		t.Errorf("repo has %d Go why-comments, exceeding ratchet ceiling %d; remove a comment or justify raising maxWhyComments", totalWhy, maxWhyComments)
	}
}

func TestCommentRules(t *testing.T) {
	long := strings.Repeat("a long story ", 10)
	for _, c := range []struct {
		name, file, src string
		problems, why   int
	}{
		{name: "build tag", file: "a.go", src: "//go:build linux && !cgo\n\npackage a\n"},
		{name: "build tag with prose", file: "a.go", src: "//go:build only on my machine\n\npackage a\n", problems: 1},
		{name: "embed", file: "a.go", src: "package a\n\n//go:embed x.txt\nvar x string\n"},
		{name: "made-up go directive", file: "a.go", src: "package a\n\n//go:whatever I like to say\nvar x string\n", problems: 1},
		{name: "nolint with a linter and a reason", file: "a.go", src: "package a\n\nvar x = 1 //nolint:mnd // set by the protocol\n"},
		{name: "nolint without a linter", file: "a.go", src: "package a\n\nvar x = 1 //nolint because I say so\n", problems: 1},
		{name: "nolint with a long story", file: "a.go", src: "package a\n\nvar x = 1 //nolint:mnd // " + long + "\n", problems: 1},
		{name: "generated file", file: "a.go", src: "// Code generated by x. DO NOT EDIT.\n\npackage a\n\n// Anything goes.\nvar x = 1\n"},
		{name: "generated by hand", file: "a.go", src: "// Code generated by hand, with love.\n\npackage a\n", problems: 1},
		{name: "why", file: "a.go", src: "package a\n\n// why: the driver\n// needs it\nvar x = 1\n", why: 1},
		{name: "why in a test", file: "a_test.go", src: "package a\n\n// why: the driver needs it\nvar x = 1\n", problems: 1},
		{name: "plain comment", file: "a.go", src: "package a\n\n// X is one.\nvar X = 1\n", problems: 1},
		{name: "folder called build", file: "tools/build/a.go", src: "package a\n\n// X is one.\nvar X = 1\n", problems: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			problems, why := checkComments(c.file, []byte(c.src))
			if len(problems) != c.problems || why != c.why {
				t.Errorf("got %d why-comments and problems %q, want %d and %d problems", why, problems, c.why, c.problems)
			}
		})
	}
}
