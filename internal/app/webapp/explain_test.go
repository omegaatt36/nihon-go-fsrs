package webapp

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

const explainReply = `{"candidates":[{"content":{"parts":[{"text":"て形是「書いて」。"}]}}]}`

// newExplainTestHandler serves the drills with Gemini configured and a fake
// model behind the text tutor.
func newExplainTestHandler(t *testing.T, status, limit int) (*Handler, *fakeGemini, *fakeAIUsage) {
	t.Helper()
	cat := testutil.Catalog()
	quizzes := practice.BuildQuizzes(cat)
	usage := newFakeAIUsage()
	h, err := newHandler(Params{
		Quiz:          quizzes.Kana,
		WordQuiz:      quizzes.Word,
		VerbQuiz:      quizzes.Verb,
		AdjectiveQuiz: quizzes.Adjective,
		ParticleQuiz:  quizzes.Particle,
		ClozeQuiz:     quizzes.Cloze,
		KanjiQuiz:     quizzes.Kanji,
		Catalog:       cat,
		Allowlist:     NewAllowlist(""),
		DevMode:       true,
		Sessions:      NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey:  "secret-key",
		AIUsage:       usage,
		AIDailyLimits: map[domain.AIFeature]int{domain.AIExplain: limit},
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	putSession(t, h.sessions, "test-session", 0)
	gemini := newFakeGemini(t, status, explainReply)
	h.readingTutor.client = gemini.client
	h.readingTutor.endpoint = "https://gemini.invalid/generate"
	return h, gemini, usage
}

type explainedVerb struct {
	verbAnswerView
	Explain string
}

// missVerb asks one te-form question and answers it, right or wrong.
func missVerb(t *testing.T, h *Handler, correct bool) explainedVerb {
	t.Helper()
	q := decodeEnvelope[verbQuizView](t, serve(t, h.handleQuiz, "/ui/quiz?kind=verb&form=te&set=all", nil)).Data
	picked := "ZZZ-WRONG-ON-PURPOSE"
	if correct {
		picked = q.Answer
	}
	form := url.Values{"kind": {"verb"}, "form": {"te"}, "set": {"all"}, "key": {q.Word.ItemKey()}, "picked": {picked}}
	return decodeEnvelope[explainedVerb](t, serve(t, h.handleAnswer, "/ui/answer", form)).Data
}

func postExplain(h *Handler, ticket string) *httptest.ResponseRecorder {
	return serveStatus(h.handleExplain, "/ui/api/explain", url.Values{"ticket": {ticket}})
}

func TestExplainTicketOnlyAfterAMiss(t *testing.T) {
	h, _, _ := newExplainTestHandler(t, http.StatusOK, 5)
	if got := missVerb(t, h, true); got.Explain != "" {
		t.Errorf("a correct answer carries an explain ticket")
	}
	if got := missVerb(t, h, false); got.Correct || got.Explain == "" {
		t.Errorf("a miss carries no explain ticket: %+v", got)
	}

	off, _, _ := newExplainTestHandler(t, http.StatusOK, 0)
	if got := missVerb(t, off, false); got.Explain != "" {
		t.Errorf("a miss carries a ticket with explanations turned off")
	}
}

func TestExplainAnswersFromTheGradedResult(t *testing.T) {
	h, gemini, usage := newExplainTestHandler(t, http.StatusOK, 5)
	miss := missVerb(t, h, false)

	rec := postExplain(h, miss.Explain)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	got := decodeEnvelope[struct{ Answer string }](t, rec)
	if got.View != "explain_answer" || !strings.Contains(got.Data.Answer, "書いて") {
		t.Errorf("response = %q %+v, want the model's explanation", got.View, got.Data)
	}
	if gemini.gotKey != "secret-key" {
		t.Errorf("model called with key %q", gemini.gotKey)
	}
	prompt := modelPrompt(t, gemini)
	if !strings.Contains(prompt, `"Drill":"verb"`) || !strings.Contains(prompt, "ZZZ-WRONG-ON-PURPOSE") || !strings.Contains(prompt, miss.Answer) {
		t.Errorf("prompt lacks the drill, the pick or the correct answer: %s", prompt)
	}
	if strings.Contains(prompt, "NextHref") || strings.Contains(prompt, "Explain") {
		t.Errorf("prompt carries page-only fields: %s", prompt)
	}
	if usage.total(domain.AIExplain) != 1 {
		t.Errorf("counted %d explanations, want 1", usage.total(domain.AIExplain))
	}
}

func modelPrompt(t *testing.T, gemini *fakeGemini) string {
	t.Helper()
	contents, _ := gemini.gotBody["contents"].([]any)
	if len(contents) != 1 {
		t.Fatalf("model request contents = %v", gemini.gotBody["contents"])
	}
	parts, _ := contents[0].(map[string]any)["parts"].([]any)
	if len(parts) != 1 {
		t.Fatalf("model request parts = %v", contents[0])
	}
	text, _ := parts[0].(map[string]any)["text"].(string)
	return text
}

func TestExplainRejectsTicketsItDidNotIssue(t *testing.T) {
	h, _, usage := newExplainTestHandler(t, http.StatusOK, 5)
	miss := missVerb(t, h, false)

	otherUser, err := h.sealExplainTicket(explainTicket{UserID: 99, View: "verb_result", Issued: time.Now().Unix(), Result: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	expired, err := h.sealExplainTicket(explainTicket{UserID: 0, View: "verb_result", Issued: time.Now().Add(-explainTicketTTL - time.Minute).Unix(), Result: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	tampered := []byte(miss.Explain)
	tampered[len(tampered)/2] ^= 'A' ^ 'B'

	for name, ticket := range map[string]string{
		"empty":      "",
		"not base64": "!!!",
		"tampered":   string(tampered),
		"other user": otherUser,
		"expired":    expired,
	} {
		t.Run(name, func(t *testing.T) {
			if rec := postExplain(h, ticket); rec.Code != http.StatusBadRequest {
				t.Errorf("status %d, want 400", rec.Code)
			}
		})
	}
	if usage.total(domain.AIExplain) != 0 || len(usage.days) != 0 {
		t.Errorf("a rejected ticket touched the quota")
	}
}

// The key is new at every start, so a ticket from an earlier process no
// longer opens.
func TestExplainTicketDoesNotOutliveTheProcess(t *testing.T) {
	h, _, _ := newExplainTestHandler(t, http.StatusOK, 5)
	miss := missVerb(t, h, false)
	restarted, _, _ := newExplainTestHandler(t, http.StatusOK, 5)
	if rec := postExplain(restarted, miss.Explain); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", rec.Code)
	}
}

func TestExplainReturnsQuotaWhenModelFails(t *testing.T) {
	h, _, usage := newExplainTestHandler(t, http.StatusInternalServerError, 1)
	miss := missVerb(t, h, false)
	if rec := postExplain(h, miss.Explain); rec.Code != http.StatusBadGateway {
		t.Fatalf("status %d, want 502", rec.Code)
	}
	if got := usage.total(domain.AIExplain); got != 0 {
		t.Errorf("a failed model call kept %d of the quota", got)
	}
}

func TestExplainStopsAtDailyLimit(t *testing.T) {
	h, _, _ := newExplainTestHandler(t, http.StatusOK, 1)
	miss := missVerb(t, h, false)
	if rec := postExplain(h, miss.Explain); rec.Code != http.StatusOK {
		t.Fatalf("first explanation: status %d", rec.Code)
	}
	if rec := postExplain(h, miss.Explain); rec.Code != http.StatusTooManyRequests {
		t.Errorf("second explanation: status %d, want 429", rec.Code)
	}
}

func TestExplainPromptDrill(t *testing.T) {
	for view, want := range map[string]string{"verb_result": "verb", "result": "kana", "vocab_result": "vocab"} {
		prompt, err := explainPrompt(explainTicket{View: view, Result: []byte(`{"NextHref":"/x","Picked":"a"}`)})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(prompt, `"Drill":"`+want+`"`) || strings.Contains(prompt, "NextHref") {
			t.Errorf("%s: prompt = %s", view, prompt)
		}
	}
}
