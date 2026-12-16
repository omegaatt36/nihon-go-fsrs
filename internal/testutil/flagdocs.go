package testutil

import (
	"os"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
)

// AssertFlagsDocumented fails t unless the Markdown file at docPath has, for
// every flag, a table row naming `--flag` that also names each of its
// environment variables and aliases and, when it has one, its default value.
func AssertFlagsDocumented(t testing.TB, docPath string, flags []cli.Flag) {
	t.Helper()
	raw, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatal(err)
	}
	rows := make(map[string]string)
	for line := range strings.SplitSeq(string(raw), "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 2 {
			continue
		}
		for name := range strings.FieldsSeq(strings.NewReplacer("`", " ", ",", " ").Replace(cells[1])) {
			if strings.HasPrefix(name, "--") {
				rows[name] = line
			}
		}
	}
	for _, f := range flags {
		names := f.Names()
		row, ok := rows["--"+names[0]]
		if !ok {
			t.Errorf("%s has no row for --%s", docPath, names[0])
			continue
		}
		doc, ok := f.(cli.DocGenerationFlag)
		if !ok {
			continue
		}
		want := doc.GetEnvVars()
		for _, alias := range names[1:] {
			want = append(want, "--"+alias)
		}
		if def := strings.Trim(doc.GetValue(), `"`); def != "" && def != "0" && def != "false" {
			want = append(want, def)
		}
		for _, w := range want {
			if !strings.Contains(row, "`"+w+"`") {
				t.Errorf("%s row for --%s does not name `%s`", docPath, names[0], w)
			}
		}
	}
}
