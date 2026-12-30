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

// RenderError sends an error the browser does not show word for word.
func RenderError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// RenderUserError sends an error whose message the browser shows.
func RenderUserError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "user_facing": true})
}

// RenderAnswerConflict answers when err says that another answer was already saved for this
// attempt, and reports whether it did.
func RenderAnswerConflict(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, study.ErrAnswerConflict) {
		return false
	}
	RenderUserError(w, r, http.StatusConflict, LocaleText(r, "A different answer was already saved for this attempt.", "這次作答已儲存另一個答案。"))
	return true
}

// RequestLocale is the interface language of a request, en or zh-TW.
func RequestLocale(r *http.Request) string {
	if r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Nihongo-Locale")), "en") {
		return "en"
	}
	return "zh-TW"
}

// LocaleText picks the text for the request's interface language.
func LocaleText(r *http.Request, en, zh string) string {
	if RequestLocale(r) == "en" {
		return en
	}
	return zh
}

// InputMode is how an answer was given.
type InputMode string

const (
	InputChoice InputMode = "choice"
	InputType   InputMode = "type"
)

// History is the mode as the answer history keeps it.
func (m InputMode) History() study.InputMode {
	if m == InputType {
		return study.InputType
	}
	return study.InputChoice
}

// SameAnswer compares two answers without case or outer spaces.
func SameAnswer(a, b string) bool { return NormalizeAnswer(a) == NormalizeAnswer(b) }

// NormalizeAnswer drops case and outer spaces.
func NormalizeAnswer(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// CourseScope narrows a drill to a course, up to a lesson.
type CourseScope struct {
	Course int64
	Lesson int
	// Only leaves out the earlier lessons.
	Only bool
	// Plan asks what a step of the day's lesson still needs.
	Plan bool
}

// ParseCourseScope reads the scope of a quiz link, and whether it has one.
func ParseCourseScope(v url.Values) (CourseScope, bool) {
	id, err := strconv.ParseInt(v.Get("course"), 10, 64)
	if err != nil || id <= 0 {
		return CourseScope{}, false
	}
	lesson, err := strconv.Atoi(v.Get("lesson"))
	if err != nil || lesson < 1 {
		lesson = 1
	}
	return CourseScope{Course: id, Lesson: lesson, Only: v.Get("scope") == "only", Plan: v.Get("plan") == "1"}, true
}

// Query is the scope as the end of a quiz link.
func (s CourseScope) Query() string {
	if s.Course == 0 {
		return ""
	}
	q := "&course=" + strconv.FormatInt(s.Course, 10) + "&lesson=" + strconv.Itoa(s.Lesson)
	if s.Only {
		q += "&scope=only"
	}
	if s.Plan {
		q += "&plan=1"
	}
	return q
}

// DueNextHref links to the review round, over some kinds or all.
func DueNextHref(only ...study.ItemKind) string {
	params := url.Values{"kind": {"due"}}
	for _, kind := range only {
		params.Add("only", string(kind))
	}
	return "/ui/quiz?" + params.Encode()
}
