package japanese

import "testing"

func TestExamPlanEstimatesRemainingAndCapacity(t *testing.T) {
	p := examPlan(100, 20, 10, 10)
	if p.Remaining != 80 || p.StudyDays != 8 || p.NeededPerDay != 10 || p.Capacity != 40 || p.Fits {
		t.Fatalf("unexpected plan: %+v", p)
	}
	p = examPlan(10, 20, 1, 10)
	if p.Remaining != 0 || p.StudyDays != 1 || !p.Fits {
		t.Fatalf("unexpected finished plan: %+v", p)
	}
}
