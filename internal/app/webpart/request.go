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

func RenderUserError(w http.ResponseWriter, _ *http.Request, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg, "user_facing": true})
}

func RenderAnswerConflict(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, study.ErrAnswerConflict) {
		return false
	}
	RenderUserError(w, r, http.StatusConflict, LocaleText(r, "A different answer was already saved for this attempt.", "這次作答已儲存另一個答案。"))
	return true
}

func RequestLocale(r *http.Request) string {
	if r != nil && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Nihongo-Locale")), "en") {
		return "en"
	}
	return "zh-TW"
}

func LocaleText(r *http.Request, en, zh string) string {
	if RequestLocale(r) == "en" {
		return en
	}
	return zh
}

type InputMode string

const (
	InputChoice InputMode = "choice"
	InputType   InputMode = "type"
)

func (m InputMode) History() study.InputMode {
	if m == InputType {
		return study.InputType
	}
	return study.InputChoice
}

func SameAnswer(a, b string) bool { return NormalizeAnswer(a) == NormalizeAnswer(b) }

func NormalizeAnswer(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

type CourseScope struct {
	Course int64
	Lesson int
	Only   bool
	Plan   bool
}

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

func DueNextHref(only ...study.ItemKind) string {
	params := url.Values{"kind": {"due"}}
	for _, kind := range only {
		params.Add("only", string(kind))
	}
	return "/ui/quiz?" + params.Encode()
}
