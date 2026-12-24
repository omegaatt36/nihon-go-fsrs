package webapp

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// languageHost is the Handler as a study language's drills and pages see it.
type languageHost struct{ h *Handler }

var _ webpart.Host = languageHost{}

func (d languageHost) Catalog() *domain.Catalog       { return d.h.catalog }
func (d languageHost) Scheduler() *practice.Scheduler { return d.h.scheduler }

func (d languageHost) Render(w http.ResponseWriter, r *http.Request, view string, data any) error {
	return d.h.render(w, r, view, data)
}

func (d languageHost) RenderAnswer(w http.ResponseWriter, r *http.Request, userID int64, view string, correct bool, data any) error {
	return d.h.renderAnswer(w, r, userID, view, correct, data)
}

func (d languageHost) RenderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64) {
	d.h.renderPlanUnavailable(w, r, userID)
}

func (d languageHost) RenderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request)) {
	d.h.renderNothingToAsk(w, r, userID, now, empty)
}

func (d languageHost) RenderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error) {
	d.h.renderProgressUnavailable(w, r, msg, err)
}

func (d languageHost) RenderDueUnavailable(w http.ResponseWriter, r *http.Request) {
	d.h.renderDueUnavailable(w, r)
}

func (d languageHost) RecordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool {
	return d.h.recordAnswer(w, r, userID, kind, direction, key, correct, mode)
}

func (d languageHost) NoteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string) {
	d.h.noteMistake(r, userID, kind, direction, key, expected)
}

func (d languageHost) AnswersTyped(r *http.Request, userID int64, kind study.ItemKind, direction string) bool {
	return d.h.loadDrillInputs(r, userID).typed(kind, direction)
}

func (d languageHost) OwnWords(ctx context.Context, userID int64) ([]domain.Word, error) {
	return d.h.loadOwnWords(ctx, userID)
}

func (d languageHost) CourseFilter(ctx context.Context, userID int64, scope webpart.CourseScope, base practice.WordFilter) (practice.WordFilter, bool, error) {
	return d.h.courseFilter(ctx, userID, scope, base)
}

func (d languageHost) HasCourses() bool { return d.h.courses != nil }

func (d languageHost) CoursesEnabled(w http.ResponseWriter, r *http.Request) bool {
	return d.h.coursesEnabled(w, r)
}

func (d languageHost) Courses(ctx context.Context, userID int64) ([]course.Course, error) {
	return d.h.loadCourses(ctx, userID)
}

func (d languageHost) PreviewSentence(ctx context.Context, userID int64, s course.Sentence, fromDueQueue bool) webpart.SentencePreview {
	return d.h.previewSentence(ctx, userID, s, fromDueQueue)
}

func (d languageHost) SentenceRuby(ctx context.Context, text string) []domain.RubySegment {
	return d.h.sentenceRuby(ctx, text)
}

func (d languageHost) TextbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool) {
	return d.h.textbookScope(ctx, userID)
}

// hasPage reports whether the study language brought the page of that name.
func (h *Handler) hasPage(name string) bool {
	return slices.ContainsFunc(h.pages, func(p webpart.Page) bool { return p.Name == name })
}

// signedIn serves next to a signed-in learner and asks anyone else to sign in.
func (h *Handler) signedIn(next func(http.ResponseWriter, *http.Request, int64)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if userID, ok := h.requireAuth(w, r); ok {
			next(w, r, userID)
		}
	}
}
