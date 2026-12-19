package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

// issueToken gives the test learner a token named name with scope.
func issueToken(t *testing.T, h *Handler, name, scope string) string {
	t.Helper()
	issued, err := h.accessTokens.Issue(context.Background(), accesstoken.IssueRequest{UserID: 0, Name: name, Scope: scope}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return issued.Secret
}

// listToolNames lists the MCP tools secret may see.
func listToolNames(t *testing.T, server http.Handler, secret string) []string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("MCP-Protocol-Version", "2025-11-25")
	req.Header.Set("Authorization", "Bearer "+secret)
	rec := httptest.NewRecorder()
	server.ServeHTTP(rec, req)
	var resp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	names := make([]string, 0, len(resp.Result.Tools))
	for _, tool := range resp.Result.Tools {
		names = append(names, tool.Name)
	}
	return names
}

func reviewSuggestions(t *testing.T, h *Handler) []reviewSuggestionView {
	t.Helper()
	return decodeEnvelope[reviewView](t, serve(t, h.handleReview, "/ui/api/review", nil)).Data.Suggestions
}

// An assistant may only suggest a card; the sentence drill asks it once the
// learner adds it, and a dismissed suggestion never reaches the drill.
func TestSuggestedCardsWaitForTheLearner(t *testing.T) {
	h, server, readSecret := newMCPTestHandler(t, nil)
	writeSecret := issueToken(t, h, "Claude", domain.ScopeProgressRead+" "+domain.ScopeCardsSuggest)

	if names := listToolNames(t, server, readSecret); strings.Contains(strings.Join(names, " "), "suggest_sentence_card") {
		t.Errorf("read-only token lists %v, want no suggest tool", names)
	}
	if names := listToolNames(t, server, writeSecret); !strings.Contains(strings.Join(names, " "), "suggest_sentence_card") {
		t.Errorf("suggest token lists %v, want the suggest tool", names)
	}
	card := `{"ja":"コーヒーをください。","meaning":"請給我咖啡。","said":"コーヒーがください。","note":"を"}`
	if _, res := callTool(t, server, readSecret, "suggest_sentence_card", card); !res.IsError {
		t.Errorf("read-only token suggested a card: %+v", res)
	}
	if status, res := callTool(t, server, writeSecret, "suggest_sentence_card", card); status != http.StatusOK || res.IsError {
		t.Fatalf("suggest = %d %+v", status, res)
	}
	if _, res := callTool(t, server, writeSecret, "suggest_sentence_card", `{"ja":"水をのみます。","meaning":"我喝水。"}`); res.IsError {
		t.Fatalf("second suggestion = %+v", res)
	}

	waiting := reviewSuggestions(t, h)
	if len(waiting) != 2 || waiting[0].Source != "Claude" || waiting[0].Said != "コーヒーがください。" || waiting[1].JA != "水をのみます。" {
		t.Fatalf("waiting = %+v, want both suggestions from Claude, oldest first", waiting)
	}
	answer := url.Values{"kind": {"sentence"}, "key": {"コーヒーをください。"}, "picked": {"コーヒーをください。"}}
	if rec := serveStatus(h.handleAnswer, "/ui/api/answer", answer); rec.Code != http.StatusBadRequest {
		t.Errorf("answer before adding: status %d, want 400 as the sentence is not a card yet", rec.Code)
	}

	added := decodeEnvelope[suggestionView](t, serve(t, h.handleSuggestionAdd, "/ui/api/suggestions/add", url.Values{"id": {strconv.FormatInt(waiting[0].ID, 10)}}))
	if added.View != "suggestion" || added.Data.ID == 0 {
		t.Fatalf("add = %+v, want the new correction's id", added)
	}
	serve(t, h.handleSuggestionDismiss, "/ui/api/suggestions/dismiss", url.Values{"id": {strconv.FormatInt(waiting[1].ID, 10)}})

	if left := reviewSuggestions(t, h); len(left) != 0 {
		t.Errorf("suggestions after answering = %+v, want none", left)
	}
	saved, err := h.corrections.Corrections(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Target != "コーヒーをください。" || saved[0].Said != "コーヒーがください。" {
		t.Fatalf("corrections = %+v, want only the added suggestion", saved)
	}
	if got := decodeEnvelope[sentenceAnswerView](t, serve(t, h.handleAnswer, "/ui/api/answer", answer)).Data; !got.Correct {
		t.Errorf("answer after adding = %+v, want the card drilled", got)
	}
}

func TestSuggestionRequestsRefuse(t *testing.T) {
	h, server, _ := newMCPTestHandler(t, nil)
	writeSecret := issueToken(t, h, "Claude", domain.ScopeProgressRead+" "+domain.ScopeCardsSuggest)
	for name, args := range map[string]string{
		"no meaning":      `{"ja":"コーヒーをください。"}`,
		"nothing changed": `{"ja":"はい。","meaning":"是。","said":"はい"}`,
		"unknown field":   `{"ja":"はい。","meaning":"是。","card":"x"}`,
		"too long":        `{"ja":"` + strings.Repeat("あ", domain.CorrectionMaxRunes+1) + `","meaning":"是。"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, res := callTool(t, server, writeSecret, "suggest_sentence_card", args); !res.IsError {
				t.Errorf("suggest = %+v, want a tool error", res)
			}
		})
	}
	for name, handle := range map[string]http.HandlerFunc{"add": h.handleSuggestionAdd, "dismiss": h.handleSuggestionDismiss} {
		t.Run(name+" unknown id", func(t *testing.T) {
			if rec := serveStatus(handle, "/ui/api/suggestions/"+name, url.Values{"id": {"999"}}); rec.Code != http.StatusNotFound {
				t.Errorf("status %d, want 404", rec.Code)
			}
		})
	}
}

// The consent page offers suggestions only when the app asks, ticked, and the
// learner can untick it.
func TestOAuthConsentLetsTheLearnerDeclineSuggestions(t *testing.T) {
	tests := []struct {
		name      string
		scope     string
		tick      bool
		wantBox   bool
		wantScope string
	}{
		{name: "read only", scope: "progress:read", wantScope: "progress:read"},
		{name: "suggest allowed", scope: "progress:read cards:suggest", tick: true, wantBox: true, wantScope: "progress:read cards:suggest"},
		{name: "suggest declined", scope: "progress:read cards:suggest", wantBox: true, wantScope: "progress:read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, routes, _ := newOAuthTestHandler(t)
			edit := func(q url.Values) {
				q.Set("scope", tt.scope)
				if tt.tick {
					q.Set("suggest_cards", "1")
				}
			}
			rec := httptest.NewRecorder()
			routes.ServeHTTP(rec, authenticatedTestRequest(http.MethodGet, oauthAuthorizePath+"?"+authorizeQuery(edit).Encode(), nil))
			if got := strings.Contains(rec.Body.String(), `name="suggest_cards"`); got != tt.wantBox {
				t.Errorf("consent page offers suggestions = %v, want %v", got, tt.wantBox)
			}
			loc := consentWith(t, routes, edit, "allow")
			status, body := tokenRequest(t, routes, url.Values{
				"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "code_verifier": {testCodeVerifier},
				"client_id": {testClientID}, "redirect_uri": {testRedirectURI}, "resource": {testPublicURL + mcpPath},
			})
			if status != http.StatusOK || body["scope"] != tt.wantScope {
				t.Errorf("code exchange = %d, scope %v; want %q", status, body["scope"], tt.wantScope)
			}
		})
	}
}

func TestAgentsTokenMaySuggest(t *testing.T) {
	h, store := newTestHandlerWithStore(t)
	tokens, err := accesstoken.New(store)
	if err != nil {
		t.Fatal(err)
	}
	h.accessTokens = tokens
	postAgents(h, url.Values{"action": {"create"}, "name": {"reader"}, "days": {"30"}})
	view := decodeEnvelope[agentsView](t, postAgents(h, url.Values{"action": {"create"}, "name": {"writer"}, "days": {"30"}, "suggest": {"1"}})).Data
	if !view.Suggest || len(view.Tokens) != 2 {
		t.Fatalf("agents = %+v, want suggestions offered and two tokens", view)
	}
	for _, token := range view.Tokens {
		if token.CanSuggest != (token.Name == "writer") {
			t.Errorf("token %s CanSuggest = %v", token.Name, token.CanSuggest)
		}
	}
}
