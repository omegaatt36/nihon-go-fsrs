package webpart

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ai"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// Host is the web app as a study language's drills and pages see it.
type Host interface {
	Renderer
	Recorder
	Learner
	Assistant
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
	// PreviewSentence is what to show of s before asking it, when the learner
	// has never answered it in any drill; zero otherwise and in the review queue.
	PreviewSentence(ctx context.Context, userID int64, s course.Sentence, fromDueQueue bool) SentencePreview
	// SentenceRuby gives a sentence the dictionary readings of its words; nil
	// when it has none to show.
	SentenceRuby(ctx context.Context, text string) []domain.RubySegment
}

// SentencePreview shows a textbook sentence the learner has never answered,
// in the sentence or the word-order drill, before it is asked: First is set,
// and Ruby comes only with it.
type SentencePreview struct {
	First bool
	// Ruby is the sentence with dictionary readings over its kanji words.
	Ruby []domain.RubySegment
	// Audio is the sentence's clip, sent with First or a listening question.
	Audio string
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
	// FindWord looks an item key up in the word list, then among OwnWords.
	FindWord(ctx context.Context, userID int64, key string) (domain.Word, bool)
	// WordProgress returns what the learner knows of the word list; false when
	// there is no word list or their progress cannot be read.
	WordProgress(ctx context.Context, userID int64) (progress.Words, bool)
	// LocalTime is now in the time zone of the learner's daily plan.
	LocalTime(ctx context.Context, userID int64, now time.Time) time.Time
	// CourseFilter keeps the words of scope's lessons, after base. It reports
	// false when the learner has no such course.
	CourseFilter(ctx context.Context, userID int64, scope CourseScope, base practice.WordFilter) (practice.WordFilter, bool, error)
	// HasCourses reports whether this server keeps textbooks at all.
	HasCourses() bool
	// CoursesEnabled is HasCourses for a request; when it returns false it has
	// rendered the reason.
	CoursesEnabled(w http.ResponseWriter, r *http.Request) bool
	// Courses returns the learner's textbooks in the order they were imported.
	Courses(ctx context.Context, userID int64) ([]course.Course, error)
	// TextbookScope returns what the learner's focused textbook has taught;
	// false when the focus is not a textbook.
	TextbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool)
	// FocusedSeries returns the learner's focused textbook series; false when
	// the focus is not a textbook.
	FocusedSeries(ctx context.Context, userID int64) (course.Series, bool)
}

// Assistant asks the AI for a learner, within the limits all its features share.
type Assistant interface {
	// AIAvailable reports whether the learner may see and use feature. The
	// daily quota is checked only by AskAI.
	AIAvailable(ctx context.Context, userID int64, feature domain.AIFeature) bool
	// Tutor returns the AI's instructions for the request's learner language.
	Tutor(r *http.Request) domain.TutorInstructions
	// AskAI sends prompt to the model and hands the answer to read. An answer
	// read refuses costs the learner none of the day's uses.
	AskAI(ctx context.Context, userID int64, feature domain.AIFeature, prompt ai.Prompt, read func(answer string) error) error
	// RenderAIError answers a request whose AskAI failed.
	RenderAIError(w http.ResponseWriter, r *http.Request, feature domain.AIFeature, err error)
}
