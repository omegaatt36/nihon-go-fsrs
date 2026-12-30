package drill

import "testing"

func TestCoursePolicyIsANewValueEachCall(t *testing.T) {
	changed := CoursePolicy()
	changed.ExtraDailyStarts["grammar"] = 1
	changed.RolloutDirections["vocab"] = map[string]bool{"listening": true}
	fresh := CoursePolicy()
	if len(fresh.ExtraDailyStarts) != 1 || len(fresh.RolloutDirections) != 2 {
		t.Errorf("a changed policy reached another app: %+v", fresh)
	}
}
