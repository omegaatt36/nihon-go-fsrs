package webapp

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

var errStubRead = errors.New("stub read failed")

// stubProgressReads fails the progress reads a test sets and leaves the rest
// to the real store.
type stubProgressReads struct {
	*sqlite.Store
	seenErr, planErr, missedErr error
}

func (s stubProgressReads) SeenKeys(ctx context.Context, userID int64, kind study.ItemKind, direction string) (map[string]struct{}, error) {
	if s.seenErr != nil {
		return nil, s.seenErr
	}
	return s.Store.SeenKeys(ctx, userID, kind, direction)
}

func (s stubProgressReads) DailyPlan(ctx context.Context, userID int64, now time.Time) (study.DailyPlan, error) {
	if s.planErr != nil {
		return study.DailyPlan{}, s.planErr
	}
	return s.Store.DailyPlan(ctx, userID, now)
}

func (s stubProgressReads) MostMissed(ctx context.Context, userID int64, kind study.ItemKind, limit int) ([]study.Progress, error) {
	if s.missedErr != nil {
		return nil, s.missedErr
	}
	return s.Store.MostMissed(ctx, userID, kind, limit)
}

// stubFailingCourses cannot list any courses.
type stubFailingCourses struct{ course.Store }

func (stubFailingCourses) Courses(context.Context, int64) ([]course.Summary, error) {
	return nil, errStubRead
}

// wantUnavailable checks that url answers 503 and logs why, rather than
// rendering a view such as "today's new items are done".
func wantUnavailable(t *testing.T, h *Handler, url string) {
	t.Helper()
	logs := captureLogsWebapp(t)
	rec := serveStatus(h.handleQuiz, url, nil)
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, want 503, body = %s", rec.Code, firstLineExcerpt(rec.Body.String()))
	}
	if got := logs.String(); !strings.Contains(got, `"level":"ERROR"`) || !strings.Contains(got, errStubRead.Error()) {
		t.Errorf("log = %q, want the read error", got)
	}
}

func TestEveryDrillReportsAFailedProgressRead(t *testing.T) {
	h, store := newTestHandlerTeaching(t, nil, domain.ItemKinds...)
	importSampleCourse(t, h)
	h.scheduler = practice.NewScheduler(stubProgressReads{Store: store, seenErr: errStubRead})
	urls := []string{"/ui/quiz?kind=vocab&direction=by_shape"}
	for _, kind := range domain.ItemKinds {
		urls = append(urls, "/ui/quiz?kind="+string(kind))
	}
	for _, url := range urls {
		t.Run(url, func(t *testing.T) { wantUnavailable(t, h, url) })
	}
}

// With every word marked known there is nothing to ask. Which of the two
// reasons to show depends on the daily plan, so a failed plan read is no reason.
func TestVocabQuizReportsAFailedPlanRead(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	for _, key := range h.wordLevels[domain.SetAllWords] {
		if err := store.Mark(t.Context(), 0, key, domain.MarkKnown); err != nil {
			t.Fatal(err)
		}
	}
	h.scheduler = practice.NewScheduler(stubProgressReads{Store: store, planErr: errStubRead})
	wantUnavailable(t, h, "/ui/quiz?kind=vocab")
}

// A due card whose course cannot be read is not a stale card to skip: skipping
// it would tell the learner that nothing is due.
func TestDueQuizReportsAFailedCourseRead(t *testing.T) {
	for _, kind := range []study.ItemKind{domain.ItemSentence, domain.ItemOrder, domain.ItemGrammar, domain.ItemLessonWord, domain.ItemVocab} {
		t.Run(string(kind), func(t *testing.T) {
			h, store := newTestHandlerTeaching(t, nil, domain.ItemKinds...)
			seedDueProgress(t, store, kind, "", "from a course")
			h.courses = stubFailingCourses{h.courses}
			wantUnavailable(t, h, "/ui/quiz?kind=due")
		})
	}
}

func TestMistakesRoundReportsAFailedRead(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	h.scheduler = practice.NewScheduler(stubProgressReads{Store: store, missedErr: errStubRead})
	wantUnavailable(t, h, "/ui/quiz?kind=mistakes")
}
