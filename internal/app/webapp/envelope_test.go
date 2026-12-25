package webapp

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// envelope mirrors apiView with a typed payload, so a test decodes a response
// straight into the handler's own view struct.
type envelope[T any] struct {
	View string `json:"view"`
	Data T      `json:"data"`
}

func decodeEnvelope[T any](t *testing.T, rec *httptest.ResponseRecorder) envelope[T] {
	t.Helper()
	keepResponse(t, rec.Body.Bytes())
	var e envelope[T]
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode envelope (status %d): %v: %s", rec.Code, err, firstLineExcerpt(rec.Body.String()))
	}
	return e
}

// keepResponse saves an answer to API_RESPONSES_DIR, when that is set, for
// scripts/check-api-types.mjs to compare with the frontend's types.
func keepResponse(t *testing.T, body []byte) {
	t.Helper()
	dir := os.Getenv("API_RESPONSES_DIR")
	if dir == "" {
		return
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256(body))
	if err := os.WriteFile(filepath.Join(dir, name), body, 0o600); err != nil {
		t.Fatal(err)
	}
}

// serve runs handler on an authenticated request for user 0 and requires 200.
// A non-nil form makes it a form POST.
func serve(t *testing.T, handler http.HandlerFunc, target string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	rec := serveStatus(handler, target, form)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: status = %d, body: %s", target, rec.Code, firstLineExcerpt(rec.Body.String()))
	}
	return rec
}

func serveStatus(handler http.HandlerFunc, target string, form url.Values) *httptest.ResponseRecorder {
	method := http.MethodGet
	var req *http.Request
	if form != nil {
		method = http.MethodPost
		req = authenticatedTestRequest(method, target, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		req = authenticatedTestRequest(method, target, nil)
	}
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func firstLineExcerpt(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

func decodeEnvelopeError(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode error body: %v: %s", err, rec.Body.String())
	}
	return body.Error
}

// question is the union of every question view's fields the answer form needs.
type question struct {
	Mode         domain.Mode
	Direction    string
	Form         domain.VerbForm
	Set          string
	Prompt       string
	PromptAudio  bool
	Answer       string
	Hiragana     string
	Word         domain.Word
	Sentence     struct{ Key, Prefix string }
	StemOnly     bool
	FromDueQueue bool
	NextHref     string
}

var kindOfQuestionView = map[string]string{
	"quiz": "kana", "type_kana": "kana",
	"vocab_quiz": "vocab", "type_vocab": "vocab",
	"verb_quiz": "verb", "adjective_quiz": "adjective", "particle_quiz": "particle", "cloze_quiz": "cloze",
}

// answerForm mirrors the frontend's answerBody: the item's identity and how it
// was asked, never its answer.
func answerForm(view string, q question, picked string) url.Values {
	kind := kindOfQuestionView[view]
	form := url.Values{"kind": {kind}, "picked": {picked}, "set": {q.Set}}
	switch kind {
	case "kana":
		form.Set("key", q.Hiragana)
		form.Set("mode", string(q.Mode))
		form.Set("direction", q.Direction)
	case "vocab":
		form.Set("key", q.Word.ItemKey())
		form.Set("direction", q.Direction)
		if q.StemOnly {
			form.Set("stem", "1")
		}
	case "verb", "adjective":
		form.Set("key", q.Word.ItemKey())
		form.Set("form", string(q.Form))
	default:
		form.Set("key", q.Sentence.Key)
		form.Set("prefix", q.Sentence.Prefix)
	}
	if q.FromDueQueue {
		form.Set("due", "1")
	}
	return form
}

// itemKey is the progress key a question is about.
func (q question) itemKey(view string) string {
	switch kindOfQuestionView[view] {
	case "kana":
		return q.Hiragana
	case "particle", "cloze":
		return q.Sentence.Key
	default:
		return q.Word.ItemKey()
	}
}
