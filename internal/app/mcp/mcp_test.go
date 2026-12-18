package mcp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/mcp"
)

type ownerKey struct{}

// stubAuth grants the token "good" to owner 7, refuses "narrow" for scope,
// "busy" for rate, and every other token as invalid.
type stubAuth struct{}

func (stubAuth) Authenticate(ctx context.Context, token string) (context.Context, error) {
	switch token {
	case "good":
		return context.WithValue(ctx, ownerKey{}, 7), nil
	case "narrow":
		return nil, mcp.ErrInsufficientScope
	case "busy":
		return nil, mcp.ErrRateLimited
	case "broken":
		return nil, errors.New("store down")
	default:
		return nil, mcp.ErrInvalidToken
	}
}

func newServer(t *testing.T) *mcp.Server {
	t.Helper()
	s, err := mcp.New(mcp.Config{
		Name: "test", Version: "1.0", Instructions: "Read the owner.",
		Auth: stubAuth{}, ResourceMetadata: "https://app.test/.well-known/oauth-protected-resource/mcp", Scope: "progress:read",
		Tools: []mcp.Tool{
			{
				Name: "owner", Description: "Who owns the token.", ReadOnly: true,
				Call: func(ctx context.Context, args json.RawMessage) (any, error) {
					if err := mcp.DecodeArgs(args, &struct{}{}); err != nil {
						return nil, err
					}
					return map[string]any{"owner": ctx.Value(ownerKey{})}, nil
				},
			},
			{
				Name: "fail",
				Call: func(context.Context, json.RawMessage) (any, error) { return nil, errors.New("boom") },
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

const modernMeta = `"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28"}`

type call struct {
	method  string
	body    string
	headers map[string]string
}

func modern(method, body string, extra ...string) call {
	h := map[string]string{"Authorization": "Bearer good", "MCP-Protocol-Version": mcp.Version, "Mcp-Method": method}
	for i := 0; i+1 < len(extra); i += 2 {
		h[extra[i]] = extra[i+1]
	}
	return call{method: http.MethodPost, body: body, headers: h}
}

func legacy(body, version string) call {
	h := map[string]string{"Authorization": "Bearer good"}
	if version != "" {
		h["MCP-Protocol-Version"] = version
	}
	return call{method: http.MethodPost, body: body, headers: h}
}

func (c call) do(s *mcp.Server) *httptest.ResponseRecorder {
	r := httptest.NewRequest(c.method, "https://app.test/mcp", strings.NewReader(c.body))
	r.Header.Set("Content-Type", "application/json")
	for k, v := range c.headers {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func TestServerAnswers(t *testing.T) {
	t.Parallel()
	toolsCall := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"owner","arguments":{},` + modernMeta + `}}`
	tests := []struct {
		name       string
		call       call
		wantStatus int
		// wantBody lists substrings the body must contain.
		wantBody []string
	}{
		{
			name:       "modern tool call",
			call:       modern("tools/call", toolsCall, "Mcp-Name", "owner"),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"resultType":"complete"`, `"structuredContent":{"owner":7}`, `"isError":false`},
		},
		{
			name:       "modern tool call with base64 name",
			call:       modern("tools/call", toolsCall, "Mcp-Name", "=?base64?b3duZXI=?="),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"structuredContent":{"owner":7}`},
		},
		{
			name:       "modern tools/list",
			call:       modern("tools/list", `{"jsonrpc":"2.0","id":"a","method":"tools/list","params":{`+modernMeta+`}}`),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"name":"owner"`, `"readOnlyHint":true`, `"inputSchema":{"type":"object","additionalProperties":false}`},
		},
		{
			name:       "discover",
			call:       modern("server/discover", `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{`+modernMeta+`}}`),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"supportedVersions":["2026-07-28","2025-11-25"`, `"instructions":"Read the owner."`},
		},
		{
			name:       "tool error is a result",
			call:       modern("tools/call", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"owner","arguments":{"x":1},`+modernMeta+`}}`, "Mcp-Name", "owner"),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"isError":true`, `invalid arguments`},
		},
		{
			name:       "failing tool is an internal error",
			call:       modern("tools/call", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"fail",`+modernMeta+`}}`, "Mcp-Name", "fail"),
			wantStatus: http.StatusInternalServerError,
			wantBody:   []string{`"code":-32603`},
		},
		{
			name:       "unknown tool",
			call:       modern("tools/call", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"nope",`+modernMeta+`}}`, "Mcp-Name", "nope"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32602`, `Unknown tool: nope`},
		},
		{
			name:       "unknown method",
			call:       modern("prompts/list", `{"jsonrpc":"2.0","id":1,"method":"prompts/list","params":{`+modernMeta+`}}`),
			wantStatus: http.StatusNotFound,
			wantBody:   []string{`"code":-32601`},
		},
		{
			name:       "method header mismatch",
			call:       modern("tools/list", toolsCall, "Mcp-Name", "owner"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32020`},
		},
		{
			name:       "name header mismatch",
			call:       modern("tools/call", toolsCall, "Mcp-Name", "fail"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32020`},
		},
		{
			name:       "missing name header",
			call:       modern("tools/call", toolsCall),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32020`},
		},
		{
			name:       "body version differs from header",
			call:       modern("tools/list", `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32020`},
		},
		{
			name:       "unsupported version",
			call:       legacy(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, "1900-01-01"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32022`, `"requested":"1900-01-01"`},
		},
		{
			name:       "legacy initialize",
			call:       legacy(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"c","version":"1"}}}`, ""),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"protocolVersion":"2025-06-18"`, `"serverInfo":{"name":"test","version":"1.0"}`},
		},
		{
			name:       "legacy initialize with an unknown version gets the newest legacy one",
			call:       legacy(`{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`, ""),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"protocolVersion":"2025-11-25"`},
		},
		{
			name:       "legacy tool call",
			call:       legacy(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"owner"}}`, "2025-11-25"),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"structuredContent":{"owner":7}`},
		},
		{
			name:       "legacy unknown method stays 200",
			call:       legacy(`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`, "2025-11-25"),
			wantStatus: http.StatusOK,
			wantBody:   []string{`"code":-32601`},
		},
		{
			name:       "notification",
			call:       legacy(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, "2025-11-25"),
			wantStatus: http.StatusAccepted,
		},
		{
			name:       "batch",
			call:       legacy(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, "2025-11-25"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32600`},
		},
		{
			name:       "parse error",
			call:       legacy(`{"jsonrpc":`, "2025-11-25"),
			wantStatus: http.StatusBadRequest,
			wantBody:   []string{`"code":-32700`},
		},
		{
			name:       "GET has no stream",
			call:       call{method: http.MethodGet, headers: map[string]string{"Authorization": "Bearer good"}},
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "foreign origin",
			call:       modern("ping", `{}`, "Origin", "https://evil.test"),
			wantStatus: http.StatusForbidden,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			w := tt.call.do(newServer(t))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			for _, want := range tt.wantBody {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("body %s lacks %s", w.Body, want)
				}
			}
		})
	}
}

func TestServerRefusesTokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		authorization string
		wantStatus    int
		wantChallenge string
	}{
		{name: "no token", wantStatus: http.StatusUnauthorized, wantChallenge: `Bearer resource_metadata="https://app.test/.well-known/oauth-protected-resource/mcp", scope="progress:read"`},
		{name: "not bearer", authorization: "Basic Zm9vOmJhcg==", wantStatus: http.StatusUnauthorized, wantChallenge: `Bearer resource_metadata=`},
		{name: "bad token", authorization: "Bearer nope", wantStatus: http.StatusUnauthorized, wantChallenge: `Bearer error="invalid_token", resource_metadata=`},
		{name: "narrow token", authorization: "Bearer narrow", wantStatus: http.StatusForbidden, wantChallenge: `Bearer error="insufficient_scope"`},
		{name: "rate limited", authorization: "Bearer busy", wantStatus: http.StatusTooManyRequests},
		{name: "store failure", authorization: "bearer broken", wantStatus: http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := legacy(`{"jsonrpc":"2.0","id":1,"method":"ping"}`, "2025-11-25")
			delete(c.headers, "Authorization")
			if tt.authorization != "" {
				c.headers["Authorization"] = tt.authorization
			}
			w := c.do(newServer(t))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if got := w.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, tt.wantChallenge) {
				t.Errorf("WWW-Authenticate = %q, want prefix %q", got, tt.wantChallenge)
			}
		})
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	t.Parallel()
	call := func(context.Context, json.RawMessage) (any, error) { return nil, nil }
	tests := []struct {
		name string
		cfg  mcp.Config
	}{
		{name: "no authenticator", cfg: mcp.Config{}},
		{name: "tool without call", cfg: mcp.Config{Auth: stubAuth{}, Tools: []mcp.Tool{{Name: "a"}}}},
		{name: "duplicate tool", cfg: mcp.Config{Auth: stubAuth{}, Tools: []mcp.Tool{{Name: "a", Call: call}, {Name: "a", Call: call}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := mcp.New(tt.cfg); err == nil {
				t.Fatal("New accepted a bad config")
			}
		})
	}
}

// scopedAuth grants "reader" only the server's scope and "writer" the
// suggest scope too.
type scopedAuth struct{}

func (scopedAuth) Authenticate(ctx context.Context, token string) (context.Context, error) {
	switch token {
	case "reader":
		return mcp.GrantScope(ctx, "progress:read"), nil
	case "writer":
		return mcp.GrantScope(ctx, "progress:read cards:suggest"), nil
	default:
		return nil, mcp.ErrInvalidToken
	}
}

func TestScopedToolsNeedTheirScope(t *testing.T) {
	t.Parallel()
	s, err := mcp.New(mcp.Config{
		Name: "test", Version: "1.0", Auth: scopedAuth{}, Scope: "progress:read",
		Tools: []mcp.Tool{
			{Name: "read", ReadOnly: true, Call: func(context.Context, json.RawMessage) (any, error) { return map[string]any{}, nil }},
			{
				Name: "suggest", Additive: true, Scope: "cards:suggest",
				Call: func(context.Context, json.RawMessage) (any, error) { return map[string]any{"added": true}, nil },
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	list := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	suggest := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"suggest","arguments":{}}}`
	tests := []struct {
		name     string
		token    string
		body     string
		want     []string
		wantNone []string
	}{
		{name: "reader's list", token: "reader", body: list, want: []string{`"name":"read"`}, wantNone: []string{`"name":"suggest"`}},
		{name: "writer's list", token: "writer", body: list, want: []string{`"name":"read"`, `"name":"suggest"`, `"destructiveHint":false`}},
		{name: "reader calls", token: "reader", body: suggest, want: []string{`"isError":true`, "allow cards:suggest"}, wantNone: []string{`"added"`}},
		{name: "writer calls", token: "writer", body: suggest, want: []string{`"isError":false`, `"structuredContent":{"added":true}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			c := legacy(tt.body, "2025-11-25")
			c.headers["Authorization"] = "Bearer " + tt.token
			w := c.do(s)
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d; body %s", w.Code, w.Body)
			}
			for _, want := range tt.want {
				if !strings.Contains(w.Body.String(), want) {
					t.Errorf("body %s lacks %s", w.Body, want)
				}
			}
			for _, unwanted := range tt.wantNone {
				if strings.Contains(w.Body.String(), unwanted) {
					t.Errorf("body %s has %s", w.Body, unwanted)
				}
			}
		})
	}
}
