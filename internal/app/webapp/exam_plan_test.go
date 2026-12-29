package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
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

func TestExamPlanCountsKnownMarksAndRejectsEmptyLevel(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	date := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	base := decodeEnvelope[examPlanView](t, serve(t, h.handleExamPlan, "/ui/exam-plan?set=n5&minutes=15&date="+date, nil)).Data
	if !base.Calculated || base.Error != "" || base.Total == 0 || base.Learned != 0 || base.Remaining != base.Total {
		t.Fatalf("plan = %+v, want every N5 word remaining for a learner with no reviews", base)
	}

	if err := store.Mark(context.Background(), 0, h.wordLevels[domain.SetN5][0], domain.MarkKnown); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	afterKnown := decodeEnvelope[examPlanView](t, serve(t, h.handleExamPlan, "/ui/exam-plan?set=n5&minutes=15&date="+date, nil)).Data
	if afterKnown.Learned != 1 || afterKnown.Remaining != base.Total-1 {
		t.Errorf("after MarkKnown: %+v, want Learned=1 Remaining=%d", afterKnown, base.Total-1)
	}

	emptyStore, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { emptyStore.Close() })
	cat := domain.DefaultCatalog()
	quizzes := jpquiz.BuildQuizzes(cat)
	emptyH, err := newJapaneseHandler(jpquiz.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word}, Params{
		Scheduler: practice.NewScheduler(emptyStore, jpquiz.Policy()),
		Catalog:   cat,
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { emptyH.sessions.Close() })
	putSession(t, emptyH.sessions, "test-session", 0)

	req := httptest.NewRequest(http.MethodGet, "/ui/exam-plan?set=n2&minutes=15&date="+date, nil)
	req.Header.Set("X-Nihongo-Locale", "en")
	signIn(emptyH, req, 0)
	rec := httptest.NewRecorder()
	emptyH.handleExamPlan(rec, req)
	emptyView := decodeEnvelope[examPlanView](t, rec).Data
	if emptyView.Calculated || !strings.Contains(emptyView.Error, "No vocabulary") {
		t.Errorf("empty N2 plan = %+v, want Calculated=false and error", emptyView)
	}
}
