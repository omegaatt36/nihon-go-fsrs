package courseimport

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

// Textbook content is copyrighted, so the only course files the repository may
// hold are self-written fixtures under a testdata directory. The check runs on
// every file git would commit, tracked or new.
func TestRepoHoldsNoCourseFiles(t *testing.T) {
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("git", "-C", root, "ls-files", "-z", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Skipf("git ls-files: %v", err)
	}
	for p := range strings.SplitSeq(strings.TrimRight(string(out), "\x00"), "\x00") {
		if !courseFile(p) || slices.Contains(strings.Split(filepath.ToSlash(p), "/"), "testdata") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, p))
		if err != nil {
			continue
		}
		if _, err := course.Parse(bytes.NewReader(raw), domain.JapaneseLessonRules); err == nil {
			t.Errorf("%s parses as a textbook course; keep course files out of the repository, or put a self-written fixture under testdata/", p)
		}
	}
}

func TestSampleCourseImports(t *testing.T) {
	store := &memStore{courses: map[string]course.Course{}, current: map[string]int{}}
	res, err := ImportDir(t.Context(), store, testutil.Catalog(), 7, "testdata")
	if err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 || res.Lessons != 2 || res.Words != 4 || res.Matched+res.Own != 4 || len(res.Failed) != 0 {
		t.Errorf("result = %+v, want the sample's 2 lessons and 4 words, all drillable", res)
	}
}
