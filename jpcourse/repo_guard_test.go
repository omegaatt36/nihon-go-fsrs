package jpcourse

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/courseimport"
)

var writtenForThisProject = []string{"cmd/english-web/courses/work-english.json"}

func TestRepoHoldsNoCourseFiles(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Skipf("git ls-files: %v", err)
	}
	for p := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		if !courseimport.IsCourseFile(p) || slices.Contains(strings.Split(filepath.ToSlash(p), "/"), "testdata") || slices.Contains(writtenForThisProject, filepath.ToSlash(p)) {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		if _, err := course.Parse(bytes.NewReader(raw), LessonRules); err == nil {
			t.Errorf("%s parses as a textbook course; keep course files out of the repository, or put a self-written fixture under testdata/", p)
		}
	}
}
