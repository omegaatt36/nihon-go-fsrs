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

type Host interface {
	Renderer
	Recorder
	Learner
	Assistant
	Catalog() *domain.Catalog
	Scheduler() *practice.Scheduler
}

type Renderer interface {
	Render(w http.ResponseWriter, r *http.Request, view string, data any) error
	RenderAnswer(w http.ResponseWriter, r *http.Request, userID int64, view string, correct bool, data any) error
	RenderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64)
	RenderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request))
	RenderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error)
	RenderDueUnavailable(w http.ResponseWriter, r *http.Request)
	PreviewSentence(ctx context.Context, userID int64, s course.Sentence, at Asking) SentencePreview
	SentenceRuby(ctx context.Context, text string) []domain.RubySegment
}

type SentencePreview struct {
	First bool
	Ruby  []domain.RubySegment
	Audio string
}

type Recorder interface {
	RecordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool
	NoteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string)
}

type Learner interface {
	AnswersTyped(r *http.Request, userID int64, kind study.ItemKind, direction string) bool
	OwnWords(ctx context.Context, userID int64) ([]domain.Word, error)
	FindWord(ctx context.Context, userID int64, key string) (domain.Word, bool)
	WordProgress(ctx context.Context, userID int64) (progress.Words, bool)
	LocalTime(ctx context.Context, userID int64, now time.Time) time.Time
	CourseFilter(ctx context.Context, userID int64, scope CourseScope, base practice.WordFilter) (practice.WordFilter, bool, error)
	HasCourses() bool
	CoursesEnabled(w http.ResponseWriter, r *http.Request) bool
	Courses(ctx context.Context, userID int64) ([]course.Course, error)
	TextbookScope(ctx context.Context, userID int64) (progress.TextbookScope, bool)
	FocusedSeries(ctx context.Context, userID int64) (course.Series, bool)
}

type Assistant interface {
	AIAvailable(ctx context.Context, userID int64, feature domain.AIFeature) bool
	Tutor(r *http.Request) domain.TutorInstructions
	AskAI(ctx context.Context, userID int64, feature domain.AIFeature, prompt ai.Prompt, read func(answer string) error) error
	RenderAIError(w http.ResponseWriter, r *http.Request, feature domain.AIFeature, err error)
}
