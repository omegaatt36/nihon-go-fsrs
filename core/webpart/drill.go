// Package webpart is what a language and the web app need from each other. A language describes
// its drills, pages and rules as Parts, and the web app lends them a Host.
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
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

// Parts is what a language adds to the web app. Every field is optional: what is left out is not
// offered.
type Parts struct {
	// Drills can be offered with the drills any course has. The app picks and orders them in
	// webapp.Params.Drills.
	Drills []Drill
	Pages  []Page
	// WordLevels are the levels of the word list, in the order they are learned.
	WordLevels []WordLevel
	// Dictionary gives the reading of a sentence that has none.
	Dictionary Dictionary
	// Credits are the sources the about page names, and Feeds those of the reading pages.
	Credits []Credit
	Feeds   []Credit
	// Shadowing picks the day's sentences to repeat aloud; done holds the ones already repeated
	// today. Without it the learner repeats the sentences of their courses.
	Shadowing func(ctx context.Context, userID int64, now time.Time, done map[string]bool) ShadowRound
	// Readable lists the passages the learner can read with the words they know.
	Readable func(ctx context.Context, userID int64, known progress.Words) []ReadablePassage
	// Pronounce scores a recording. Without it the pages offer no scoring.
	Pronounce func(w http.ResponseWriter, r *http.Request, userID int64)
	// Labels are the names of the drills' settings, sent to the browser.
	Labels map[string]any
	// Kana is the kana table, for a language written in it.
	Kana []map[string]string
	// Digest names the words, mission topics and cards of the study log and of Live missions.
	Digest practice.DigestOptions
	// Scenes are those of role-play and of Live missions, in order. Without them, the built-in
	// everyday scenes are offered.
	Scenes []roleplay.Scenario
	Speech Speech
	// KeyText is how a progress key reads in a study log; without it, the key itself.
	KeyText func(key string) string
	// Mistake names the slip behind a wrong answer, if it is a known one.
	Mistake  func(learner.Mistake) (MistakePattern, bool)
	Textbook Textbook
	Contents Contents
}

// WordLevel is one level of a word list, such as JLPT N5.
type WordLevel struct {
	ID    string
	Label string
	// Tracked levels are always on the home page; another shows once the learner has started it.
	Tracked bool
	// Keys are the progress keys of its words.
	Keys []string
}

// Dictionary reads text in the language taught.
type Dictionary interface {
	// Ruby splits text into pieces with their readings.
	Ruby(text string) ([]language.RubySegment, error)
	// Reading is the reading of the whole text, and whether it has one.
	Reading(text string) (string, bool, error)
}

// Credit is a source whose data the app uses.
type Credit struct {
	Name    string
	URL     string
	License string
}

// ShadowRound is the day's sentences to repeat aloud, the passage they come from, and the page to
// repeat them on. Article is empty when there are none.
type ShadowRound struct {
	ShadowHref string
	Article    string
	Title      string
	Sentences  []int
}

// ReadablePassage is a passage to read now. Pct is how much of it the learner knows.
type ReadablePassage struct {
	ID    string
	Title string
	Pct   int
}

// Page is a page only this language has. The browser app opens at /ui/<Name> and its data is
// served at /ui/api/<Name>, to signed-in learners.
type Page struct {
	Name string
	Get  func(w http.ResponseWriter, r *http.Request, userID int64)
	Post func(w http.ResponseWriter, r *http.Request, userID int64)
	// Requests are what else the page asks for, under /ui/api/.
	Requests []Request
}

type Request struct {
	Method string
	Path   string
	Serve  func(w http.ResponseWriter, r *http.Request, userID int64)
}

// Asking says how a question is asked.
type Asking struct {
	// Queue is set in a review round.
	Queue bool
	// Teach shows an item with its answer the first time the learner meets it.
	Teach bool
}

// Drill is one kind of question: how it is asked, graded and linked to. Typable, LabelEN,
// DetailHref, CheckAs, CourseKey and Lesson may be left out.
type Drill struct {
	// Kind is stored with the learner's progress, so it must never change.
	Kind    study.ItemKind
	Title   string
	TitleEN string
	// Enabled reports whether the drill can be asked, and answers the request itself when it
	// cannot.
	Enabled func(w http.ResponseWriter, r *http.Request) bool
	// Available reports whether the drill has any content.
	Available func() bool
	// Coverage is how much of the drill the learner has learned, and whether that could be read.
	Coverage func(ctx context.Context, userID int64) (Progress, bool)
	// Quiz asks the next question.
	Quiz func(w http.ResponseWriter, r *http.Request, userID int64)
	// Answer grades an answer and records it.
	Answer func(w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	// Askable tells which cards this learner can still be asked.
	Askable func(ctx context.Context, userID int64) AskableFunc
	// Ask asks one card, in a review round or on request.
	Ask func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool)
	// RetryHref links to a question about one item, and AgainHref to another round like the one in
	// the request.
	RetryHref func(key, direction string, typed bool) string
	AgainHref func(r *http.Request) string
	// Typable reports whether a direction can be answered by typing.
	Typable func(direction string) bool
	// Label names an item in lists. LabelEN does so in the English interface.
	Label      func(key string) string
	LabelEN    func(key string) string
	DetailHref func(key string) string
	// CheckAs is the direction a lesson check asks an item in, and the due review one that no
	// check asked.
	CheckAs func(ctx context.Context, userID int64, key string) string
	// CourseKey is set by a drill that asks a course's words: the progress key of an entry.
	CourseKey course.EntryKey
	// Lesson puts the drill on the lesson path and in the lesson check.
	Lesson LessonPart
	// OfSentences is set when the items are a course's sentences, so a sentence met here is not
	// taught again elsewhere.
	OfSentences bool
}

// AskableFunc reports whether a card can still be asked.
type AskableFunc func(practice.DueItem) (bool, error)

// AskableIn accepts the cards whose item is in keys.
func AskableIn(keys map[string]struct{}, err error) AskableFunc {
	return func(d practice.DueItem) (bool, error) {
		_, ok := keys[d.ItemKey]
		return ok, err
	}
}

// QuizContent holds a drill's question engine with the keys it can ask. The engine is nil without
// content.
type QuizContent[Q any] struct {
	Quiz  *Q
	name  string
	Keys  []string
	Known map[string]struct{}
}

// NewQuizContent reads the keys once, if there is a quiz. The name is for the message when there
// is none.
func NewQuizContent[Q any](name string, quiz *Q, keys func() []string) QuizContent[Q] {
	c := QuizContent[Q]{Quiz: quiz, name: name}
	if quiz != nil {
		c.Keys = keys()
		c.Known = KeySet(c.Keys)
	}
	return c
}

func (c QuizContent[Q]) Available() bool { return c.Quiz != nil }

// Enabled is Available, and answers the request with an error when there is none.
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

// Progress is how many items of a drill are learned. It is hidden unless Show is set.
type Progress struct {
	Show  bool
	Have  int
	Total int
}

// PoolProgress counts the learned items among keys.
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
