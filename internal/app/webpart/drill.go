package webpart

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/practice"
	"github.com/omegaatt36/nihon-go-fsrs/core/progress"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type Parts struct {
	Drills     []Drill
	Pages      []Page
	WordLevels []WordLevel
	Dictionary Dictionary
	Credits    []Credit
	Feeds      []Credit
	Shadowing  func(ctx context.Context, userID int64, now time.Time, done map[string]bool) ShadowRound
	Readable   func(ctx context.Context, userID int64, known progress.Words) []ReadablePassage
	Pronounce  func(w http.ResponseWriter, r *http.Request, userID int64)
	Labels     map[string]any
	Kana       []map[string]string
	Digest     practice.DigestOptions
	Speech     Speech
	KeyText    func(key string) string
	Mistake    func(learner.Mistake) (MistakePattern, bool)
	Textbook   Textbook
	Contents   Contents
}

type WordLevel struct {
	ID      string
	Label   string
	Tracked bool
	Keys    []string
}

type Dictionary interface {
	Ruby(text string) ([]language.RubySegment, error)
	Reading(text string) (string, bool, error)
}

type Credit struct {
	Name    string
	URL     string
	License string
}

type ShadowRound struct {
	ShadowSource string
	Article      string
	Title        string
	Sentences    []int
}

type ReadablePassage struct {
	ID    string
	Title string
	Pct   int
}

type Page struct {
	Name     string
	Get      func(w http.ResponseWriter, r *http.Request, userID int64)
	Post     func(w http.ResponseWriter, r *http.Request, userID int64)
	Requests []Request
}

type Request struct {
	Method string
	Path   string
	Serve  func(w http.ResponseWriter, r *http.Request, userID int64)
}

type Asking struct {
	Queue bool
	Teach bool
}

type Drill struct {
	Kind        study.ItemKind
	Title       string
	TitleEN     string
	Enabled     func(w http.ResponseWriter, r *http.Request) bool
	Available   func() bool
	Coverage    func(ctx context.Context, userID int64) (Progress, bool)
	Quiz        func(w http.ResponseWriter, r *http.Request, userID int64)
	Answer      func(w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	Askable     func(ctx context.Context, userID int64) AskableFunc
	Ask         func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool)
	RetryHref   func(key, direction string, typed bool) string
	AgainHref   func(r *http.Request) string
	Typable     func(direction string) bool
	Label       func(key string) string
	LabelEN     func(key string) string
	DetailHref  func(key string) string
	CheckAs     func(ctx context.Context, userID int64, key string) string
	CourseKey   course.EntryKey
	Lesson      LessonPart
	OfSentences bool
}

type AskableFunc func(practice.DueItem) (bool, error)

func AskableIn(keys map[string]struct{}, err error) AskableFunc {
	return func(d practice.DueItem) (bool, error) {
		_, ok := keys[d.ItemKey]
		return ok, err
	}
}

type QuizContent[Q any] struct {
	Quiz  *Q
	name  string
	Keys  []string
	Known map[string]struct{}
}

func NewQuizContent[Q any](name string, quiz *Q, keys func() []string) QuizContent[Q] {
	c := QuizContent[Q]{Quiz: quiz, name: name}
	if quiz != nil {
		c.Keys = keys()
		c.Known = KeySet(c.Keys)
	}
	return c
}

func (c QuizContent[Q]) Available() bool { return c.Quiz != nil }

func (c QuizContent[Q]) Enabled(w http.ResponseWriter, r *http.Request) bool {
	if c.Quiz == nil {
		RenderError(w, r, http.StatusNotImplemented, c.name+" quiz not configured")
		return false
	}
	return true
}

func KeySet(keys []string) map[string]struct{} {
	set := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}

type Progress struct {
	Show  bool
	Have  int
	Total int
}

func PoolProgress(ctx context.Context, scheduler *practice.Scheduler, userID int64, kind study.ItemKind, keys []string) Progress {
	if scheduler == nil || len(keys) == 0 {
		return Progress{}
	}
	learned, err := scheduler.LearnedKeys(ctx, userID, kind)
	if err != nil {
		return Progress{}
	}
	p := Progress{Show: true, Total: len(keys)}
	for _, k := range keys {
		if _, ok := learned[k]; ok {
			p.Have++
		}
	}
	return p
}
