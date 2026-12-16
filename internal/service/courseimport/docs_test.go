package courseimport

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var docExample = regexp.MustCompile("(?s)```(json|csv)\n(.*?)```")

// The format guide is the contract learners convert their textbooks against,
// so every example in it must import as written.
func TestCourseGuideExamplesImport(t *testing.T) {
	raw, err := os.ReadFile("../../../docs/courses.md")
	if err != nil {
		t.Fatal(err)
	}
	examples := docExample.FindAllStringSubmatch(string(raw), -1)
	if len(examples) == 0 {
		t.Fatal("docs/courses.md has no json or csv examples")
	}
	for i, m := range examples {
		if _, err := domain.ParseCourse(strings.NewReader(m[2])); err != nil {
			t.Errorf("example %d (%s): %v", i+1, m[1], err)
		}
	}
}
