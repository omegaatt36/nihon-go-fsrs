package webpart

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func RenderError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// RenderUserError is RenderError with a message the app shows the learner as it
// is.
func RenderUserError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "user_facing": true})
}

// RenderAnswerConflict answers an attempt already saved with another answer;
// false for any other error, which it leaves to the caller.
func RenderAnswerConflict(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, study.ErrAnswerConflict) {
		return false
	}
	RenderUserError(w, r, http.StatusConflict, LocaleText(r, "A different answer was already saved for this attempt.", "這次作答已儲存另一個答案。"))
	return true
}

// RequestLocale is the learner language the page is shown in.
func RequestLocale(r *http.Request) string {
	if r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Nihongo-Locale")), "en") {
		return "en"
	}
	return "zh-TW"
}

// LocaleText picks the text for the language the page is shown in.
func LocaleText(r *http.Request, en, zh string) string {
	if RequestLocale(r) == "en" {
		return en
	}
	return zh
}

// InputMode selects how the learner answers: multiple-choice or free-text typing.
// The server falls back to InputChoice when typing does not fit the drill.
type InputMode string

const (
	InputChoice InputMode = "choice"
	InputType   InputMode = "type"
)

// History maps the form's input field onto the answer-history record.
func (m InputMode) History() study.InputMode {
	if m == InputType {
		return study.InputType
	}
	return study.InputChoice
}

// SameAnswer compares answers without their case and outer spaces, so typed
// romaji scores however a phone keyboard writes it.
func SameAnswer(a, b string) bool { return NormalizeAnswer(a) == NormalizeAnswer(b) }

// NormalizeAnswer folds case so romaji compares case-insensitively; kana and
// kanji are unaffected.
func NormalizeAnswer(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// CourseScope narrows a drill to a course's lessons: every lesson up to
// Lesson, or that lesson alone when Only is set.
type CourseScope struct {
	Course int64
	Lesson int
	Only   bool
}

// ParseCourseScope reads course, lesson and scope from a quiz URL or a summary
// form. ok is false when no course is named.
func ParseCourseScope(v url.Values) (CourseScope, bool) {
	id, err := strconv.ParseInt(v.Get("course"), 10, 64)
	if err != nil || id <= 0 {
		return CourseScope{}, false
	}
	lesson, err := strconv.Atoi(v.Get("lesson"))
	if err != nil || lesson < 1 {
		lesson = 1
	}
	return CourseScope{Course: id, Lesson: lesson, Only: v.Get("scope") == "only"}, true
}

// Query is the scope's URL suffix, or nothing for the zero scope.
func (s CourseScope) Query() string {
	if s.Course == 0 {
		return ""
	}
	q := "&course=" + strconv.FormatInt(s.Course, 10) + "&lesson=" + strconv.Itoa(s.Lesson)
	if s.Only {
		q += "&scope=only"
	}
	return q
}

// DueNextHref links to the review queue's next question, which works out what
// is overdue at request time. A queue question must return this href or the run
// becomes single-drill, and it must repeat the learner's "only" filter or the
// next question ignores it.
func DueNextHref(only ...study.ItemKind) string {
	params := url.Values{"kind": {"due"}}
	for _, kind := range only {
		params.Add("only", string(kind))
	}
	return "/ui/quiz?" + params.Encode()
}
