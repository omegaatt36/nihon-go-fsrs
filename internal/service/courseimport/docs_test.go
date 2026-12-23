package courseimport

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var docExample = regexp.MustCompile("(?s)```(json|csv)\n(.*?)```")

// The format guide is the contract learners convert their textbooks against,
// so every example in it must import as written.
func TestCourseGuideExamplesImport(t *testing.T) {
	for _, page := range []string{"courses.md", "zh-TW/courses.md"} {
		t.Run(page, func(t *testing.T) {
			raw, err := os.ReadFile("../../../docs/" + page)
			if err != nil {
				t.Fatal(err)
			}
			examples := docExample.FindAllStringSubmatch(string(raw), -1)
			if len(examples) == 0 {
				t.Fatal("no json or csv examples")
			}
			for i, m := range examples {
				if _, err := course.Parse(strings.NewReader(m[2]), domain.JapaneseLessonRules); err != nil {
					t.Errorf("example %d (%s): %v", i+1, m[1], err)
				}
			}
		})
	}
}
