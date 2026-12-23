package ai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestGenerateEmptyAnswerDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"thoughts only", `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"thought":true,"text":"private"}]}}],"usageMetadata":{"thoughtsTokenCount":2048}}`, `finishReason="MAX_TOKENS" blockReason="" thoughtsTokenCount=2048`},
		{"blocked", `{"promptFeedback":{"blockReason":"SAFETY","blockReasonMessage":"private"}}`, `blockReason="SAFETY"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var gemini scriptedGemini
			answer, err := gemini.model(t, geminiReply{http.StatusOK, tc.body}).generate(t.Context(), Prompt{})
			if answer != "" || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("answer = %q, error = %v", answer, err)
			}
		})
	}
}

// scriptedGemini answers each request with the next reply and records every
// request body it served.
type scriptedGemini struct {
	bodies []map[string]any
}

type geminiReply struct {
	status int
	body   string
}

func (g *scriptedGemini) model(t *testing.T, replies ...geminiReply) *textModel {
	t.Helper()
	return newTextModel("secret", "", transportFunc(func(r *http.Request) (*http.Response, error) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("upstream body is not JSON: %v", err)
		}
		g.bodies = append(g.bodies, body)
		if len(g.bodies) > len(replies) {
			return nil, fmt.Errorf("unexpected request %d", len(g.bodies))
		}
		reply := replies[len(g.bodies)-1]
		w := httptest.NewRecorder()
		w.WriteHeader(reply.status)
		_, _ = w.Write([]byte(reply.body))
		return w.Result(), nil
	}))
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func (g *scriptedGemini) thinking(i int) any {
	config, _ := g.bodies[i]["generationConfig"].(map[string]any)
	return config["thinkingConfig"]
}

// jsonPrompt asks for an answer in JSON.
var jsonPrompt = Prompt{Text: "question", Schema: map[string]any{"type": "OBJECT"}}

const geminiOK = `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"{}"}]}}]}`

func TestGenerateAsksForLittleThinking(t *testing.T) {
	var gemini scriptedGemini
	model := gemini.model(t, geminiReply{http.StatusOK, geminiOK})
	if _, err := model.generate(t.Context(), jsonPrompt); err != nil {
		t.Fatalf("generate: %v", err)
	}
	want := map[string]any{"thinkingLevel": thinkingLevel}
	if got := gemini.thinking(0); !reflect.DeepEqual(got, want) {
		t.Errorf("thinkingConfig = %v, want %v", got, want)
	}
}

func TestGenerateDropsARejectedThinkingSetting(t *testing.T) {
	rejected := geminiReply{http.StatusBadRequest, `{"error":{"code":400,"message":"Unknown name \"thinkingLevel\" at 'generation_config.thinking_config'","status":"INVALID_ARGUMENT"}}`}
	var gemini scriptedGemini
	model := gemini.model(t, rejected, geminiReply{http.StatusOK, geminiOK}, geminiReply{http.StatusOK, geminiOK})
	for i := range 2 {
		if answer, err := model.generate(t.Context(), jsonPrompt); err != nil || answer != "{}" {
			t.Fatalf("request %d: answer = %q, error = %v", i, answer, err)
		}
	}
	if len(gemini.bodies) != 3 {
		t.Fatalf("served %d requests, want the rejected one, its retry and the next request", len(gemini.bodies))
	}
	if gemini.thinking(0) == nil || gemini.thinking(1) != nil || gemini.thinking(2) != nil {
		t.Errorf("thinkingConfig per request = %v, %v, %v; want it only on the first", gemini.thinking(0), gemini.thinking(1), gemini.thinking(2))
	}
}

func TestGenerateKeepsThinkingAfterOtherErrors(t *testing.T) {
	var gemini scriptedGemini
	model := gemini.model(t, geminiReply{http.StatusBadRequest, `{"error":{"message":"Request contains an invalid argument."}}`}, geminiReply{http.StatusOK, geminiOK})
	if _, err := model.generate(t.Context(), jsonPrompt); err == nil {
		t.Fatal("generate succeeded after a 400 that does not name thinking")
	}
	if _, err := model.generate(t.Context(), jsonPrompt); err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(gemini.bodies) != 2 || gemini.thinking(1) == nil {
		t.Errorf("served %d requests, thinking on the second = %v; want no retry and thinking kept", len(gemini.bodies), gemini.thinking(1))
	}
}

func TestGenerateReportsACutJSONAnswer(t *testing.T) {
	cut := `{"candidates":[{"finishReason":"MAX_TOKENS","content":{"parts":[{"text":"{\"reply\":\"いら"}]}}],"usageMetadata":{"thoughtsTokenCount":3900,"candidatesTokenCount":196}}`
	var gemini scriptedGemini
	model := gemini.model(t, geminiReply{http.StatusOK, cut}, geminiReply{http.StatusOK, cut})
	if _, err := model.generate(t.Context(), jsonPrompt); err == nil || !strings.Contains(err.Error(), `finishReason="MAX_TOKENS"`) || !strings.Contains(err.Error(), "thoughtsTokenCount=3900") {
		t.Errorf("JSON cut at the cap: error = %v, want the cap and token counts", err)
	}
	if answer, err := model.generate(t.Context(), Prompt{Text: "question"}); err != nil || answer == "" {
		t.Errorf("text cut at the cap: answer = %q, error = %v; want the partial answer", answer, err)
	}
}
