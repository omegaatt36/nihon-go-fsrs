package webapp

import (
	"testing"
	"time"
)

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

func TestExamPlanHandlerValidatesInput(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	got := decodeEnvelope[examPlanView](t, serve(t, h.handleExamPlan, "/ui/exam-plan?set=n5&minutes=0&date=2099-01-01", nil)).Data
	if got.Calculated || got.Error == "" {
		t.Errorf("invalid minutes: %+v, want an error and no estimate", got)
	}
}

// Every word not yet in review counts as remaining, learning or known-marked alike.
func TestExamPlanCountsRemainingAsNotYetInReview(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	date := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	got := decodeEnvelope[examPlanView](t, serve(t, h.handleExamPlan, "/ui/exam-plan?set=n5&minutes=15&date="+date, nil)).Data
	if !got.Calculated || got.Error != "" || got.Total == 0 || got.Learned != 0 || got.Remaining != got.Total {
		t.Errorf("plan = %+v, want every N5 word remaining for a learner with no reviews", got)
	}
}
