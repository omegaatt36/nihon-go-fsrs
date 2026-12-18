package webapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

func newAgentsTestHandler(t *testing.T) (*Handler, *accesstoken.Service) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	tokens, err := accesstoken.New(store)
	if err != nil {
		t.Fatalf("accesstoken.New: %v", err)
	}
	h := newTestHandler(t)
	h.accessTokens = tokens
	return h, tokens
}

func postAgents(h *Handler, form url.Values) *httptest.ResponseRecorder {
	req := authenticatedTestRequest(http.MethodPost, "/ui/api/agents", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.handleAgentsSave(rec, req)
	return rec
}

func TestAgentsIssueListAndRevoke(t *testing.T) {
	h, tokens := newAgentsTestHandler(t)
	rec := postAgents(h, url.Values{"action": {"create"}, "name": {"laptop"}, "days": {"90"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body)
	}
	created := decodeEnvelope[agentsView](t, rec).Data
	if !strings.HasPrefix(created.NewToken, accesstoken.Prefix) || len(created.Tokens) != 1 || created.Tokens[0].Name != "laptop" {
		t.Fatalf("create = %+v; want the new secret once and the token listed", created)
	}
	if created.Tokens[0].ExpiresAt == nil {
		t.Error("a 90-day token was listed without an expiry")
	}
	if _, err := tokens.Verify(context.Background(), created.NewToken, time.Now()); err != nil {
		t.Errorf("the shown secret does not verify: %v", err)
	}

	listed := httptest.NewRecorder()
	h.handleAgents(listed, authenticatedTestRequest(http.MethodGet, "/ui/api/agents", nil))
	if page := decodeEnvelope[agentsView](t, listed).Data; page.NewToken != "" || len(page.Tokens) != 1 {
		t.Errorf("list = %+v; want the token without its secret", page)
	}

	rec = postAgents(h, url.Values{"action": {"revoke"}, "id": {created.Tokens[0].ID}})
	if page := decodeEnvelope[agentsView](t, rec).Data; rec.Code != http.StatusOK || len(page.Tokens) != 0 {
		t.Fatalf("revoke = %d %+v; want no tokens left", rec.Code, page)
	}
	if _, err := tokens.Verify(context.Background(), created.NewToken, time.Now()); err == nil {
		t.Error("a revoked token still verifies")
	}
}

func TestAgentsRejects(t *testing.T) {
	tests := []struct {
		name string
		form url.Values
		want int
	}{
		{name: "unknown lifetime", form: url.Values{"action": {"create"}, "name": {"x"}, "days": {"7"}}, want: http.StatusBadRequest},
		{name: "blank name", form: url.Values{"action": {"create"}, "name": {" "}, "days": {"30"}}, want: http.StatusUnprocessableEntity},
		{name: "unknown token", form: url.Values{"action": {"revoke"}, "id": {"nope"}}, want: http.StatusNotFound},
		{name: "unknown action", form: url.Values{"action": {"grant"}}, want: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := newAgentsTestHandler(t)
			if rec := postAgents(h, tt.form); rec.Code != tt.want {
				t.Errorf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestAgentsRouteOffByDefault(t *testing.T) {
	h := newTestHandler(t)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/agents", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /ui/api/agents without tokens = %d, want 404", rec.Code)
	}
}
