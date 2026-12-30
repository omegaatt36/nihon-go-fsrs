package webpart

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Host is what the web app lends the drills and pages of a language.
type Host interface {
	Renderer
	Recorder
	Learner
	Assistant
	Scheduler() *practice.Scheduler
}

// Renderer writes answers in the shape the browser app reads.
type Renderer interface {
	// Render sends a view by name with its data.
	Render(w http.ResponseWriter, r *http.Request, view string, data any) error
	// RenderAnswer sends the result of an answer, with the state of the review round around it.
	RenderAnswer(w http.ResponseWriter, r *http.Request, userID int64, view string, correct bool, data any) error
	// RenderPlanUnavailable says that today's new items are used up, or that there is nothing to
	// ask.
	RenderPlanUnavailable(w http.ResponseWriter, r *http.Request, userID int64)
	// RenderNothingToAsk says that today's new items are used up, or calls empty when the drill
	// has nothing at all.
	RenderNothingToAsk(w http.ResponseWriter, r *http.Request, userID int64, now time.Time, empty func(http.ResponseWriter, *http.Request))
	RenderProgressUnavailable(w http.ResponseWriter, r *http.Request, msg string, err error)
	// RenderDueUnavailable answers when nothing is due.
	RenderDueUnavailable(w http.ResponseWriter, r *http.Request)
	// PreviewSentence is the sentence with its reading and recording, when it is asked for the
	// first time.
	PreviewSentence(ctx context.Context, userID int64, s course.Sentence, at Asking) SentencePreview
	// SentenceRuby is the text with the readings of the dictionary.
	SentenceRuby(ctx context.Context, text string) []language.RubySegment
}

// SentencePreview is a sentence shown before its first question.
type SentencePreview struct {
	First bool
	Ruby  []language.RubySegment
	Audio string
}

// Recorder keeps what the learner answered.
type Recorder interface {
	// RecordAnswer saves a graded answer. When it returns false it has already answered the
	// request.
	RecordAnswer(w http.ResponseWriter, r *http.Request, userID int64, kind study.ItemKind, direction, key string, correct bool, mode study.InputMode) bool
	// NoteMistake keeps a wrong answer for the mistakes page.
	NoteMistake(r *http.Request, userID int64, kind study.ItemKind, direction, key, expected string)
}

// Learner reads what the learner has set, learned and imported.
type Learner interface {
	// AnswersTyped reports whether the learner types the answers of this drill and direction.
	AnswersTyped(r *http.Request, userID int64, kind study.ItemKind, direction string) bool
	// WordProgress is what the learner knows of the words, and whether it could be read.
	WordProgress(ctx context.Context, userID int64) (progress.Words, bool)
	// LocalTime is now in the learner's time zone.
	LocalTime(ctx context.Context, userID int64, now time.Time) time.Time
	// HasCourses reports whether the server keeps courses.
	HasCourses() bool
	// CoursesEnabled is HasCourses, and answers the request when it does not.
	CoursesEnabled(w http.ResponseWriter, r *http.Request) bool
	Courses(ctx context.Context, userID int64) ([]course.Course, error)
	Course(ctx context.Context, userID, id int64) (course.Course, bool, error)
	// FocusedSeries is the textbook the learner studies now.
	FocusedSeries(ctx context.Context, userID int64) (course.Series, bool)
}

// Assistant asks the AI within the learner's limits.
type Assistant interface {
	AIAvailable(ctx context.Context, userID int64, feature ai.Feature) bool
	// Tutor is the instructions for the language of the interface.
	Tutor(r *http.Request) language.Tutor
	// AskAI passes the answer to read. An error from read is returned.
	AskAI(ctx context.Context, userID int64, feature ai.Feature, prompt ai.Prompt, read func(answer string) error) error
	RenderAIError(w http.ResponseWriter, r *http.Request, feature ai.Feature, err error)
}
