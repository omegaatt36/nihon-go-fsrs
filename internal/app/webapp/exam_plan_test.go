package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

func TestExamPlanHandlerValidatesInput(t *testing.T) {
	h, _ := newTestHandlerWithStore(t)
	got := decodeEnvelope[japanese.ExamPlanView](t, serve(t, pageHandler(t, h, "GET exam-plan"), "/ui/exam-plan?set=n5&minutes=0&date=2099-01-01", nil)).Data
	if got.Calculated || got.Error == "" {
		t.Errorf("invalid minutes: %+v, want an error and no estimate", got)
	}
}

func TestExamPlanCountsKnownMarksAndRejectsEmptyLevel(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	date := time.Now().AddDate(0, 0, 30).Format(time.DateOnly)
	base := decodeEnvelope[japanese.ExamPlanView](t, serve(t, pageHandler(t, h, "GET exam-plan"), "/ui/exam-plan?set=n5&minutes=15&date="+date, nil)).Data
	if !base.Calculated || base.Error != "" || base.Total == 0 || base.Learned != 0 || base.Remaining != base.Total {
		t.Fatalf("plan = %+v, want every N5 word remaining for a learner with no reviews", base)
	}

	if err := store.Mark(context.Background(), 0, levelKeys(h, domain.SetN5)[0], domain.MarkKnown); err != nil {
		t.Fatalf("Mark: %v", err)
	}
	afterKnown := decodeEnvelope[japanese.ExamPlanView](t, serve(t, pageHandler(t, h, "GET exam-plan"), "/ui/exam-plan?set=n5&minutes=15&date="+date, nil)).Data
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
	emptyH, err := newHandler(japaneseParams(japanese.Options{Catalog: cat, Quizzes: jpquiz.Quizzes{Kana: quizzes.Kana, Word: quizzes.Word}}, Params{
		Scheduler: practice.NewScheduler(emptyStore, jpquiz.Policy()),
		Allowlist: NewAllowlist(""),
		DevMode:   true,
		Sessions:  NewSessionStore(newMemorySessionRepo()),
	}))
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() { emptyH.sessions.Close() })
	putSession(t, emptyH.sessions, "test-session", 0)

	req := httptest.NewRequest(http.MethodGet, "/ui/exam-plan?set=n2&minutes=15&date="+date, nil)
	req.Header.Set("X-Nihongo-Locale", "en")
	signIn(emptyH, req, 0)
	rec := httptest.NewRecorder()
	pageHandler(t, emptyH, "GET exam-plan")(rec, req)
	emptyView := decodeEnvelope[japanese.ExamPlanView](t, rec).Data
	if emptyView.Calculated || !strings.Contains(emptyView.Error, "No vocabulary") {
		t.Errorf("empty N2 plan = %+v, want Calculated=false and error", emptyView)
	}
}
