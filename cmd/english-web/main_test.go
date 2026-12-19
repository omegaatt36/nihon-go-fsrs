package main

import (
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

func TestFlagsDocumented(t *testing.T) {
	testutil.AssertFlagsDocumented(t, "../../docs/english-prototype.md", flags())
}

func TestEnglishStudyLanguageIsComplete(t *testing.T) {
	if err := englishForMandarin.Validate(); err != nil {
		t.Fatal(err)
	}
	for tag, tutor := range englishForMandarin.Tutor {
		for name, text := range map[string]string{
			"explain": tutor.Explain, "mnemonic": tutor.Mnemonic, "reading tutor": tutor.ReadingTutor,
			"live coach": tutor.LiveCoach, "live review": tutor.LiveReview, "role-play": tutor.RolePlay,
			"live mission": tutor.LiveMission(domain.RolePlayScenarios()[0]),
		} {
			if strings.Contains(text, "Japanese") || strings.Contains(text, "日文") || strings.Contains(text, "日語") {
				t.Errorf("%s instruction for %s names Japanese: %q", name, tag, text)
			}
		}
	}
}

// The sample course has two lessons of words, examples and a dialogue.
func TestSampleCourseImports(t *testing.T) {
	parsed, err := domain.ParseCourseFor(strings.NewReader(sampleCourse), englishForMandarin.CourseRules)
	if err != nil {
		t.Fatalf("ParseCourseFor: %v", err)
	}
	course := (&domain.Catalog{}).BuildCourse(parsed)
	if len(course.Lessons) != 2 {
		t.Fatalf("lessons = %d, want 2", len(course.Lessons))
	}
	for _, l := range course.Lessons {
		if len(l.Entries) == 0 || len(l.Examples) < 4 || len(l.Dialogue) == 0 {
			t.Errorf("lesson %d has %d words, %d examples and %d dialogue lines", l.Number, len(l.Entries), len(l.Examples), len(l.Dialogue))
		}
	}
}
