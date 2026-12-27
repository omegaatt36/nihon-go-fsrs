// Package webpart is what a study language builds its own parts on: the
// drills and pages the shared web app serves, and what the web app lends them.
// It keeps the language's code out of the web app and lets neither import the
// other.
package webpart

import (
	"context"
	"net/http"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/course"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/progress"
)

// Parts are what a study language adds to the shared web app.
type Parts struct {
	// Drills are the drills only this language has.
	Drills []Drill
	// Pages are the screens only this language has, besides its drills.
	Pages []Page
	// WordLevels holds the word list's item keys by JLPT level; empty leaves
	// out the pages that count progress through a level.
	WordLevels map[domain.WordSet][]string
	// Dictionary reads the language's text; nil shows sentences without
	// readings and leaves pronunciation unscored.
	Dictionary Dictionary
	// Credits name what the parts are built on, and Feeds the remote sources
	// the pages read from, for the about page.
	Credits []Credit
	Feeds   []Credit
	// Shadowing plans the day's shadowing step; nil leaves it out of the day.
	// done holds the item keys of the sentences shadowed since the day began.
	Shadowing func(ctx context.Context, userID int64, now time.Time, done map[string]bool) ShadowRound
	// Readable lists the built-in texts the learner can read with the words
	// they know, easiest first, for the home page; nil lists none.
	Readable func(ctx context.Context, userID int64, known progress.Words) []ReadablePassage
}

// Dictionary tells how the language's text is read.
type Dictionary interface {
	// Ruby splits text into words with their readings.
	Ruby(text string) ([]domain.RubySegment, error)
	// Reading is text as it sounds; false when a word's reading is unknown.
	Reading(text string) (string, bool, error)
}

// Credit names one piece of software or content the app is built on.
type Credit struct {
	Name    string
	URL     string
	License string
}

// ShadowRound is what is left of the day's shadowing step. Article is empty once
// the step is done or when there is nothing to shadow.
type ShadowRound struct {
	// ShadowSource is the reading source of Article: the focused textbook's
	// example sentences when they have clips, otherwise the built-in passages.
	ShadowSource string
	Article      string
	Title        string
	Sentences    []int
}

// ReadablePassage is a built-in text the learner can read now.
type ReadablePassage struct {
	ID    string
	Title string
	// Pct is the share of its words the learner knows.
	Pct int
}

// Page is one screen. The browser app opens it at /ui/<Name> and loads it from
// /ui/api/<Name>, both of which exist only on a server that has the page.
type Page struct {
	Name string
	// Get serves the page's data to a signed-in learner, and Post what they
	// submit; Post is nil for a page that submits nothing.
	Get  func(w http.ResponseWriter, r *http.Request, userID int64)
	Post func(w http.ResponseWriter, r *http.Request, userID int64)
	// Requests are what the page asks of the server besides its data.
	Requests []Request
}

// Request is one thing a page asks of the server, such as saving a change. It
// is served at /ui/api/<Path> to signed-in learners.
type Request struct {
	Method string
	Path   string
	Serve  func(w http.ResponseWriter, r *http.Request, userID int64)
}

// Asking is where a drill asks a question.
type Asking struct {
	// Queue marks a review-queue question.
	Queue bool
	// Teach shows an item the learner has never answered before asking it,
	// which a review or a lesson check must not.
	Teach bool
}

// Drill is the server side of one practice drill. It owns the drill's
// content: the routes, the review queue and the review page reach it by kind
// and pass only item keys and progress directions. A kind with no drill, such
// as shadowing, is never asked as a question.
type Drill struct {
	Kind study.ItemKind
	// Title names the drill in Mandarin on every screen that lists drills;
	// TitleEN names it in the Live coach's English study log.
	Title   string
	TitleEN string
	// Enabled reports whether this server can serve the drill and, when it
	// cannot, renders the reason.
	Enabled func(w http.ResponseWriter, r *http.Request) bool
	// Available reports whether this server can serve the drill, for the
	// pages that list drills.
	Available func() bool
	// Coverage is how much of the drill the learner has learned, for the home
	// page; false leaves the drill off it.
	Coverage func(ctx context.Context, userID int64) (Progress, bool)
	// Quiz serves GET /ui/quiz?kind=<kind>.
	Quiz func(w http.ResponseWriter, r *http.Request, userID int64)
	// Answer scores POST /ui/answer; queue sends the learner back to the review queue.
	Answer func(w http.ResponseWriter, r *http.Request, userID int64, queue bool)
	// Askable returns which due items the learner can be asked now. Content
	// that lives in the learner's own rows is loaded once per call; built-in
	// content is indexed once at startup.
	Askable func(ctx context.Context, userID int64) AskableFunc
	// Ask renders the question for one due item in its progress direction,
	// linking on to nextHref.
	Ask func(w http.ResponseWriter, r *http.Request, userID int64, due practice.DueItem, nextHref string, queue bool)
	// RetryHref links the review page to a question about one item in the
	// direction the learner misses most; typed asks for typed input where the
	// drill offers it.
	RetryHref func(key, direction string, typed bool) string
	// AgainHref starts another round from a round summary, with the settings
	// the last answered question carried.
	AgainHref func(r *http.Request) string
	// Typable reports whether the drill may ask for a typed answer in a
	// progress direction once the learner's saved settings choose typing for
	// it; nil keeps the drill to choices.
	Typable func(direction string) bool
	// Label renders an item key on the review page, the mistakes notebook and
	// round summaries; nil shows the key as it is.
	Label func(key string) string
	// LabelEN is Label for the English interface; nil shows Label there too.
	LabelEN func(key string) string
	// DetailHref links an item to the page about it, or is empty for an item
	// without one; nil links none of the drill's items.
	DetailHref func(key string) string
	// CourseKey is set by a drill that asks the words of a course, and returns
	// the progress key it asks an entry under. The first offered drill with one
	// is where the course pages count, link to and check a lesson's words.
	CourseKey course.EntryKey
}

// AskableFunc reports whether the learner can be asked a due item now. An
// error means the drill's content could not be read, not that the item is gone.
type AskableFunc func(practice.DueItem) (bool, error)

// AskableIn allows the items whose key is in keys, or fails with the error met
// while loading them.
func AskableIn(keys map[string]struct{}, err error) AskableFunc {
	return func(d practice.DueItem) (bool, error) {
		_, ok := keys[d.ItemKey]
		return ok, err
	}
}

// QuizContent is what a drill asks from the loaded catalog. The drill owns it,
// so a server for another language carries none of it.
type QuizContent[Q any] struct {
	// Quiz is nil when the catalog has too few items to ask; the drill is then
	// left out.
	Quiz *Q
	// name says which quiz is missing then.
	name string
	// Keys are the items Quiz can ask, and Known the same as a set.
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

// Available is a Drill's Available.
func (c QuizContent[Q]) Available() bool { return c.Quiz != nil }

// Enabled is a Drill's Enabled.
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

// Progress is the learned fraction of a practice set. Show=false omits the figure
// entirely; a configured database with no progress still renders a real 0.
type Progress struct {
	Show  bool
	Have  int
	Total int
}

// PoolProgress is the learned part of keys, the items a drill of kind can ask.
// It has nothing to show without keys or when the progress cannot be read.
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
