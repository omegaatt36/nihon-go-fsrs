package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func newMCPTestHandler(t *testing.T, allowlist *Allowlist) (*Handler, http.Handler, string) {
	t.Helper()
	h, store := newTestHandlerWithStore(t)
	return newMCPTestHandlerOver(t, h, store, allowlist)
}

func newMCPTestHandlerOver(t *testing.T, h *Handler, store *sqlite.Store, allowlist *Allowlist) (*Handler, http.Handler, string) {
	t.Helper()
	tokens, err := accesstoken.New(store)
	if err != nil {
		t.Fatal(err)
	}
	h.accessTokens = tokens
	if allowlist != nil {
		h.access = accessFor(t, allowlist)
	}
	server, err := newProgressMCP(h)
	if err != nil {
		t.Fatal(err)
	}
	issued, err := tokens.Issue(context.Background(), accesstoken.IssueRequest{UserID: 0, Name: "test", Scope: scopeProgressRead}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return h, server, issued.Secret
}

func callTool(t *testing.T, server http.Handler, secret, name, args string) (int, mcpToolResult) {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
	req := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	req.Header.Set("Authorization", "Bearer "+secret)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	var resp struct {
		Result mcpToolResult `json:"result"`
	}
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode %s: %v", rec.Body, err)
		}
	}
	return rec.Code, resp.Result
}

type mcpToolResult struct {
	IsError           bool            `json:"isError"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	Content           []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func TestProgressToolsReadTheTokenOwner(t *testing.T) {
	h, server, secret := newMCPTestHandler(t, nil)
	answerKana(t, h, true)

	status, res := callTool(t, server, secret, "get_today", `{}`)
	if status != http.StatusOK || res.IsError {
		t.Fatalf("get_today = %d %+v", status, res)
	}
	var today todayJSON
	if err := json.Unmarshal(res.StructuredContent, &today); err != nil {
		t.Fatal(err)
	}
	if today.AnsweredToday != 1 || today.CorrectToday != 0 || today.Day == "" {
		t.Errorf("get_today = %+v; want the one wrong answer counted", today)
	}

	_, res = callTool(t, server, secret, "get_weak_items", `{"kind":"kana","limit":5}`)
	var weak weakJSON
	if err := json.Unmarshal(res.StructuredContent, &weak); err != nil {
		t.Fatal(err)
	}
	if len(weak.Items) != 1 || weak.Items[0].Wrong != 1 || weak.Items[0].Text == "" {
		t.Errorf("get_weak_items = %+v; want the missed kana", weak)
	}

	_, res = callTool(t, server, secret, "get_study_history", `{"days":3}`)
	var history historyJSON
	if err := json.Unmarshal(res.StructuredContent, &history); err != nil {
		t.Fatal(err)
	}
	if n := len(history.Days); n == 0 || history.Days[n-1].Answered != 1 {
		t.Errorf("get_study_history = %+v; want today's answer last", history)
	}

	_, res = callTool(t, server, secret, "get_textbook_position", `{}`)
	var position positionJSON
	if err := json.Unmarshal(res.StructuredContent, &position); err != nil {
		t.Fatal(err)
	}
	if position.HasTextbook || position.Note == "" {
		t.Errorf("get_textbook_position = %+v; want no textbook and a note", position)
	}
}

func TestProgressToolsReadACourseInAnotherLanguage(t *testing.T) {
	h, store := newTestHandlerTeaching(t, &englishForMandarin, drill.KindLessonWord, drill.KindSentence)
	h.appName = "english-app"
	_, server, secret := newMCPTestHandlerOver(t, h, store, nil)
	if _, res := callTool(t, server, secret, "get_textbook_position", `{}`); !strings.Contains(string(res.StructuredContent), `"note":"The learner has no textbook in focus."`) {
		t.Errorf("position without a course = %s, want no word of built-in lists", res.StructuredContent)
	}
	importEnglishCourse(t, h)
	if err := h.scheduler.RecordAnswer(t.Context(), 0, drill.KindLessonWord, drill.LessonWordRecall, "station", false, study.InputChoice, time.Now()); err != nil {
		t.Fatal(err)
	}
	status, res := callTool(t, server, secret, "get_weak_items", `{}`)
	if want := `{"kind":"lesson_word","items":[{"text":"station","meaning":"車站","correct":0,"wrong":1}]}`; status != http.StatusOK || string(res.StructuredContent) != want {
		t.Errorf("weak items = %d %s, want %s", status, res.StructuredContent, want)
	}
	if _, res := callTool(t, server, secret, "get_textbook_position", `{}`); !strings.Contains(string(res.StructuredContent), `"course":"Everyday English"`) {
		t.Errorf("position = %s, want the course", res.StructuredContent)
	}

	req := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+secret)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), "English study in english-app") {
		t.Errorf("the server introduces itself as %s", rec.Body)
	}
}

func TestProgressToolsRejectBadArguments(t *testing.T) {
	tests := []struct {
		name string
		tool string
		args string
	}{
		{name: "unknown kind", tool: "get_weak_items", args: `{"kind":"music"}`},
		{name: "limit too high", tool: "get_weak_items", args: `{"limit":500}`},
		{name: "zero days", tool: "get_study_history", args: `{"days":0}`},
		{name: "unknown argument", tool: "get_today", args: `{"user":1}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, server, secret := newMCPTestHandler(t, nil)
			status, res := callTool(t, server, secret, tt.tool, tt.args)
			if status != http.StatusOK || !res.IsError {
				t.Errorf("%s(%s) = %d %+v; want a tool error the model can fix", tt.tool, tt.args, status, res)
			}
		})
	}
}

func TestProgressMCPRefuses(t *testing.T) {
	t.Run("learner no longer allowed", func(t *testing.T) {
		_, server, secret := newMCPTestHandler(t, NewAllowlist("42"))
		if status, _ := callTool(t, server, secret, "get_today", `{}`); status != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", status)
		}
	})
	t.Run("revoked token", func(t *testing.T) {
		h, server, secret := newMCPTestHandler(t, nil)
		live, err := h.accessTokens.Personal(context.Background(), 0, time.Now())
		if err != nil || len(live) != 1 {
			t.Fatalf("Personal = %v, %v", live, err)
		}
		if err := h.accessTokens.Revoke(context.Background(), 0, live[0].ID); err != nil {
			t.Fatal(err)
		}
		if status, _ := callTool(t, server, secret, "get_today", `{}`); status != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", status)
		}
	})
	t.Run("session cookie is not a token", func(t *testing.T) {
		_, server, _ := newMCPTestHandler(t, nil)
		req := authenticatedTestRequest(http.MethodPost, mcpPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		server.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401", rec.Code)
		}
	})
}

func TestProgressMCPRoute(t *testing.T) {
	tests := []struct {
		name   string
		tokens bool
		want   int
	}{
		{name: "off by default", tokens: false, want: http.StatusNotFound},
		{name: "on with tokens", tokens: true, want: http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newTestHandler(t)
			if tt.tokens {
				h, _, _ = newMCPTestHandler(t, nil)
				server, err := newProgressMCP(h)
				if err != nil {
					t.Fatal(err)
				}
				h.mcp = server
			}
			mux := http.NewServeMux()
			h.registerRoutes(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(`{}`)))
			if rec.Code != tt.want {
				t.Errorf("POST /mcp = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
