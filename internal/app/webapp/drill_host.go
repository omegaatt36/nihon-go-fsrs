package webapp

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// drillHost is the Handler as a study language's own drills see it.
type drillHost struct{ h *Handler }

var _ webpart.Host = drillHost{}

func (d drillHost) Catalog() *domain.Catalog       { return d.h.catalog }
func (d drillHost) Scheduler() *practice.Scheduler { return d.h.scheduler }

func (d drillHost) Render(w http.ResponseWriter, r *http.Request, view string, data any) error {
	return d.h.render(w, r, view, data)
}

func (d drillHost) RenderAnswer(w http.ResponseWriter, r *http.Request, userID int64, view string, correct bool, data any) error {
	return d.h.renderAnswer(w, r, userID, view, correct, data)
}

func (d drillHost) RenderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64) {
	d.h.renderPlanUnavailable(w, r, userID)
}

func (d drillHost) RenderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request)) {
	d.h.renderNothingToAsk(w, r, userID, now, empty)
}

func (d drillHost) RenderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error) {
	d.h.renderProgressUnavailable(w, r, msg, err)
}

func (d drillHost) RenderDueUnavailable(w http.ResponseWriter, r *http.Request) {
	d.h.renderDueUnavailable(w, r)
}

func (d drillHost) RecordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool {
	return d.h.recordAnswer(w, r, userID, kind, direction, key, correct, mode)
}

func (d drillHost) NoteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string) {
	d.h.noteMistake(r, userID, kind, direction, key, expected)
}

func (d drillHost) AnswersTyped(r *http.Request, userID int64, kind study.ItemKind, direction string) bool {
	return d.h.loadDrillInputs(r, userID).typed(kind, direction)
}

func (d drillHost) OwnWords(ctx context.Context, userID int64) ([]domain.Word, error) {
	return d.h.loadOwnWords(ctx, userID)
}

func (d drillHost) CourseFilter(ctx context.Context, userID int64, scope webpart.CourseScope, base practice.WordFilter) (practice.WordFilter, bool, error) {
	return d.h.courseFilter(ctx, userID, scope, base)
}

func (d drillHost) HasCourses() bool { return d.h.courses != nil }

func (d drillHost) CoursesEnabled(w http.ResponseWriter, r *http.Request) bool {
	return d.h.coursesEnabled(w, r)
}

func (d drillHost) Courses(ctx context.Context, userID int64) ([]course.Course, error) {
	return d.h.loadCourses(ctx, userID)
}

func (d drillHost) PreviewSentence(ctx context.Context, userID int64, s course.Sentence, fromDueQueue bool) webpart.SentencePreview {
	return d.h.previewSentence(ctx, userID, s, fromDueQueue)
}

func (d drillHost) SentenceRuby(ctx context.Context, text string) []domain.RubySegment {
	return d.h.sentenceRuby(ctx, text)
}

func (d drillHost) TextbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool) {
	return d.h.textbookScope(ctx, userID)
}
