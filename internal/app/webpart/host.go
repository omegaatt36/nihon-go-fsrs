package webpart

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// Host is the web app as a study language's drills see it.
type Host interface {
	Renderer
	Recorder
	Learner
	// Catalog is the content this server loaded.
	Catalog() *domain.Catalog
	Scheduler() *practice.Scheduler
}

// Renderer answers a request with one of the web app's views.
type Renderer interface {
	Render(w http.ResponseWriter, r *http.Request, view string, data any) error
	// RenderAnswer renders a graded answer, which after a miss can also be
	// explained by the AI.
	RenderAnswer(w http.ResponseWriter, r *http.Request, userID int64, view string, correct bool, data any) error
	// RenderPlanUnavailable shows a drill with nothing eligible to ask.
	RenderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64)
	// RenderNothingToAsk is RenderPlanUnavailable for a drill with a reason of
	// its own, shown by empty while today still has room for new items.
	RenderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request))
	// RenderProgressUnavailable logs what failed and answers with an error, so
	// a failed read never looks like a drill with nothing left to ask.
	RenderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error)
	// RenderDueUnavailable shows the review queue's empty state.
	RenderDueUnavailable(w http.ResponseWriter, r *http.Request)
}

// Recorder keeps what the learner answered.
type Recorder interface {
	// RecordAnswer schedules an answer the drill graded against its own
	// content. When it returns false it has rendered the error.
	RecordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool
	// NoteMistake keeps a wrong answer for the page that finds recurring ones.
	NoteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string)
}

// Learner reads the settings and textbooks a drill follows.
type Learner interface {
	// AnswersTyped reports whether the learner chose to type the answers of
	// kind and the drill can take one typed in direction.
	AnswersTyped(r *http.Request, userID int64, kind study.ItemKind, direction string) bool
	// OwnWords returns the learner's textbook words the word list lacks.
	OwnWords(ctx context.Context, userID int64) ([]domain.Word, error)
	// CourseFilter keeps the words of scope's lessons, after base. It reports
	// false when the learner has no such course.
	CourseFilter(ctx context.Context, userID int64, scope CourseScope, base practice.WordFilter) (practice.WordFilter, bool, error)
	// TextbookScope returns what the learner's focused textbook has taught;
	// false when the focus is not a textbook.
	TextbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool)
}
