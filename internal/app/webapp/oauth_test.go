package webapp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
)

const (
	testPublicURL    = "https://app.example"
	testClientID     = "https://claude.ai/oauth/meta.json"
	testRedirectURI  = "https://claude.ai/api/mcp/auth_callback"
	testCodeVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

var testClientMetadata = `{"client_id":"` + testClientID + `","client_name":"Claude","redirect_uris":["` + testRedirectURI + `","http://localhost/callback"],"token_endpoint_auth_method":"none"}`

// newOAuthTestHandler returns a handler with tokens and OAuth on, the
// routes it serves, and a count of client metadata fetches. The test
// learner signs in with authenticatedTestRequest.
func newOAuthTestHandler(t *testing.T) (*Handler, http.Handler, *int) {
	t.Helper()
	return newOAuthTestHandlerServing(t, map[string]string{testClientID: testClientMetadata})
}

// newOAuthTestHandlerServing is newOAuthTestHandler with docs as the
// documents clients publish, by URL. The map is read at each fetch, so a
// test may change it to rotate keys.
func newOAuthTestHandlerServing(t *testing.T, docs map[string]string) (*Handler, http.Handler, *int) {
	t.Helper()
	h, store := newTestHandlerWithStore(t)
	tokens, err := accesstoken.New(store)
	if err != nil {
		t.Fatal(err)
	}
	h.accessTokens = tokens
	service, err := oauth.New(store, tokens, testPublicURL+mcpPath)
	if err != nil {
		t.Fatal(err)
	}
	if h.oauth, err = newOAuthServer(service, testPublicURL, nil, false); err != nil {
		t.Fatal(err)
	}
	h.oauth.suggest = h.cardSuggestions != nil
	fetches := 0
	h.oauth.clients.fetch = func(_ context.Context, rawURL string) ([]byte, error) {
		fetches++
		doc, ok := docs[rawURL]
		if !ok {
			return nil, errors.New("not found")
		}
		return []byte(doc), nil
	}
	if h.mcp, err = newProgressMCP(h); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	return h, mux, &fetches
}

func authorizeQuery(edit func(url.Values)) url.Values {
	sum := sha256.Sum256([]byte(testCodeVerifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {testClientID}, "redirect_uri": {testRedirectURI}, "state": {"xyz"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
		"scope": {"progress:read"}, "resource": {testPublicURL + mcpPath},
	}
	if edit != nil {
		edit(q)
	}
	return q
}

var formTokenPattern = regexp.MustCompile(`name="form_token" value="([^"]+)"`)

// consent loads the consent page as the signed-in learner and submits
// decision, returning the redirect.
func consent(t *testing.T, routes http.Handler, decision string) *url.URL {
	t.Helper()
	return consentWith(t, routes, nil, decision)
}

// consentWith is consent for an authorization request changed by edit.
func consentWith(t *testing.T, routes http.Handler, edit func(url.Values), decision string) *url.URL {
	t.Helper()
	q := authorizeQuery(edit)
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, authenticatedTestRequest(http.MethodGet, oauthAuthorizePath+"?"+q.Encode(), nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET authorize = %d %s", rec.Code, rec.Body)
	}
	m := formTokenPattern.FindStringSubmatch(rec.Body.String())
	if m == nil {
		t.Fatalf("consent page has no form token: %s", rec.Body)
	}
	q.Set("form_token", m[1])
	q.Set("decision", decision)
	return postAuthorize(t, routes, q)
}

func postAuthorize(t *testing.T, routes http.Handler, form url.Values) *url.URL {
	t.Helper()
	req := authenticatedTestRequest(http.MethodPost, oauthAuthorizePath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST authorize = %d %s", rec.Code, rec.Body)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func tokenRequest(t *testing.T, routes http.Handler, form url.Values) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, oauthTokenPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("token response Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	return rec.Code, body
}

func TestOAuthMetadata(t *testing.T) {
	_, routes, _ := newOAuthTestHandler(t)
	for path, want := range map[string]map[string]any{
		protectedResourcePath + mcpPath: {"resource": testPublicURL + mcpPath, "authorization_servers": []any{testPublicURL}},
		protectedResourcePath:           {"resource": testPublicURL + mcpPath},
		authServerMetadataPath: {
			"issuer": testPublicURL, "token_endpoint": testPublicURL + oauthTokenPath,
			"code_challenge_methods_supported": []any{"S256"}, "client_id_metadata_document_supported": true,
		},
	} {
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var doc map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); rec.Code != http.StatusOK || err != nil {
			t.Fatalf("GET %s = %d %v", path, rec.Code, err)
		}
		for k, v := range want {
			if got, _ := json.Marshal(doc[k]); string(got) != mustJSON(t, v) {
				t.Errorf("GET %s %s = %s, want %s", path, k, got, mustJSON(t, v))
			}
		}
	}

	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, mcpPath, strings.NewReader(`{}`)))
	if got := rec.Header().Get("WWW-Authenticate"); !strings.Contains(got, `resource_metadata="`+testPublicURL+protectedResourcePath+mcpPath+`"`) {
		t.Errorf("/mcp challenge = %q; want it to point at the resource metadata", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOAuthSignInFlow(t *testing.T) {
	_, routes, fetches := newOAuthTestHandler(t)

	q := authorizeQuery(nil)
	rec := httptest.NewRecorder()
	routes.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, oauthAuthorizePath+"?"+q.Encode(), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `href="/ui/?resume=%2Foauth%2Fauthorize%3F`) {
		t.Fatalf("signed-out GET authorize = %d %s; want a sign-in link back here", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" || !strings.Contains(rec.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("authorize page can be framed: %v", rec.Header())
	}

	loc := consent(t, routes, "allow")
	code := loc.Query().Get("code")
	if loc.Host != "claude.ai" || code == "" || loc.Query().Get("state") != "xyz" || loc.Query().Get("iss") != testPublicURL {
		t.Fatalf("redirect = %s; want claude.ai with code, state and iss", loc)
	}
	if *fetches != 1 {
		t.Errorf("client metadata fetched %d times, want 1 (cached)", *fetches)
	}

	status, body := tokenRequest(t, routes, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {testCodeVerifier},
		"client_id": {testClientID}, "redirect_uri": {testRedirectURI}, "resource": {testPublicURL + mcpPath},
	})
	if status != http.StatusOK || body["token_type"] != "Bearer" || body["scope"] != "progress:read" {
		t.Fatalf("code exchange = %d %v", status, body)
	}
	access, _ := body["access_token"].(string)
	refresh, _ := body["refresh_token"].(string)

	if status, res := callTool(t, routes, access, "get_today", `{}`); status != http.StatusOK || res.IsError {
		t.Errorf("get_today with the OAuth token = %d %+v", status, res)
	}

	status, body = tokenRequest(t, routes, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {testClientID}})
	if status != http.StatusOK || body["refresh_token"] == refresh {
		t.Fatalf("refresh = %d %v; want a new refresh token", status, body)
	}
	newRefresh, _ := body["refresh_token"].(string)
	if status, body = tokenRequest(t, routes, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}, "client_id": {testClientID}}); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Errorf("reused refresh token = %d %v; want invalid_grant", status, body)
	}

	req := httptest.NewRequest(http.MethodPost, oauthRevokePath, strings.NewReader(url.Values{"token": {newRefresh}, "client_id": {testClientID}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	routes.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	if status, _ := callTool(t, routes, access, "get_today", `{}`); status != http.StatusUnauthorized {
		t.Errorf("get_today after revoking the grant = %d, want 401", status)
	}
	if status, _ := tokenRequest(t, routes, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {newRefresh}, "client_id": {testClientID}}); status != http.StatusBadRequest {
		t.Errorf("refresh after revoke = %d, want 400", status)
	}
}

func TestOAuthAuthorizeRefuses(t *testing.T) {
	tests := []struct {
		name string
		edit func(url.Values)
		// wantStatus is set when the learner is told on the page; otherwise
		// the error goes back to the client as wantError.
		wantStatus int
		wantError  string
	}{
		{name: "host not allowed", edit: func(q url.Values) { q.Set("client_id", "https://evil.example/meta.json") }, wantStatus: http.StatusBadRequest},
		{name: "plain http client", edit: func(q url.Values) { q.Set("client_id", "http://claude.ai/oauth/meta.json") }, wantStatus: http.StatusBadRequest},
		{name: "unregistered redirect", edit: func(q url.Values) { q.Set("redirect_uri", "https://evil.example/cb") }, wantStatus: http.StatusBadRequest},
		{name: "no PKCE", edit: func(q url.Values) { q.Del("code_challenge") }, wantError: "invalid_request"},
		{name: "plain PKCE", edit: func(q url.Values) { q.Set("code_challenge_method", "plain") }, wantError: "invalid_request"},
		{name: "token flow", edit: func(q url.Values) { q.Set("response_type", "token") }, wantError: "unsupported_response_type"},
		{name: "write scope", edit: func(q url.Values) { q.Set("scope", "progress:write") }, wantError: "invalid_scope"},
		{name: "other resource", edit: func(q url.Values) { q.Set("resource", "https://evil.example/mcp") }, wantError: "invalid_target"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, routes, _ := newOAuthTestHandler(t)
			rec := httptest.NewRecorder()
			routes.ServeHTTP(rec, authenticatedTestRequest(http.MethodGet, oauthAuthorizePath+"?"+authorizeQuery(tt.edit).Encode(), nil))
			if tt.wantStatus != 0 {
				if rec.Code != tt.wantStatus || rec.Header().Get("Location") != "" {
					t.Errorf("GET authorize = %d to %q; want %d with no redirect", rec.Code, rec.Header().Get("Location"), tt.wantStatus)
				}
				return
			}
			loc, err := url.Parse(rec.Header().Get("Location"))
			if rec.Code != http.StatusSeeOther || err != nil || loc.Query().Get("error") != tt.wantError || loc.Query().Get("state") != "xyz" {
				t.Errorf("GET authorize = %d to %q; want %s sent back with the state", rec.Code, rec.Header().Get("Location"), tt.wantError)
			}
		})
	}

	t.Run("deny", func(t *testing.T) {
		_, routes, _ := newOAuthTestHandler(t)
		if loc := consent(t, routes, "deny"); loc.Query().Get("error") != "access_denied" || loc.Query().Get("code") != "" {
			t.Errorf("deny redirected to %s; want access_denied and no code", loc)
		}
	})
	t.Run("forged form", func(t *testing.T) {
		_, routes, _ := newOAuthTestHandler(t)
		form := authorizeQuery(nil)
		form.Set("decision", "allow")
		form.Set("form_token", "forged")
		req := authenticatedTestRequest(http.MethodPost, oauthAuthorizePath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("POST with a forged form token = %d, want 403", rec.Code)
		}
	})
	t.Run("guest", func(t *testing.T) {
		h, routes, _ := newOAuthTestHandler(t)
		sid, err := h.sessions.NewID()
		if err != nil {
			t.Fatal(err)
		}
		putSession(t, h.sessions, sid, -5)
		req := httptest.NewRequest(http.MethodGet, oauthAuthorizePath+"?"+authorizeQuery(nil).Encode(), nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("guest GET authorize = %d, want 403", rec.Code)
		}
	})
}

func TestOAuthTokenRefuses(t *testing.T) {
	_, routes, _ := newOAuthTestHandler(t)
	code := consent(t, routes, "allow").Query().Get("code")
	exchange := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {strings.Repeat("a", 43)},
		"client_id": {testClientID}, "redirect_uri": {testRedirectURI},
	}
	if status, body := tokenRequest(t, routes, exchange); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Errorf("wrong verifier = %d %v; want invalid_grant", status, body)
	}
	exchange.Set("code_verifier", testCodeVerifier)
	if status, body := tokenRequest(t, routes, exchange); status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Errorf("code reused after a failed try = %d %v; want invalid_grant", status, body)
	}
	if status, body := tokenRequest(t, routes, url.Values{"grant_type": {"password"}}); status != http.StatusBadRequest || body["error"] != "unsupported_grant_type" {
		t.Errorf("password grant = %d %v; want unsupported_grant_type", status, body)
	}
}

func TestOAuthOffWithoutPublicURL(t *testing.T) {
	_, server, _ := newMCPTestHandler(t, nil)
	h := newTestHandler(t)
	h.mcp = server
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, authServerMetadataPath, nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET %s without OAuth = %d, want 404", authServerMetadataPath, rec.Code)
	}
}

func TestMCPResource(t *testing.T) {
	for raw, want := range map[string]string{
		"https://app.example":       "https://app.example/mcp",
		"https://app.example/":      "https://app.example/mcp",
		"https://app.example:8443":  "https://app.example:8443/mcp",
		"http://localhost:8080":     "http://localhost:8080/mcp",
		"http://127.0.0.1:8080":     "http://127.0.0.1:8080/mcp",
		"http://app.example":        "",
		"https://app.example/nihon": "",
		"https://app.example/?a=b":  "",
		"app.example":               "",
	} {
		got, err := MCPResource(raw)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("MCPResource(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
}

func TestParseClientMetadata(t *testing.T) {
	tests := []struct {
		name string
		doc  string
		ok   bool
	}{
		{name: "valid", doc: testClientMetadata, ok: true},
		{name: "names another client", doc: `{"client_id":"https://claude.ai/other","redirect_uris":["https://claude.ai/cb"]}`},
		{name: "private_key_jwt without keys", doc: `{"client_id":"` + testClientID + `","redirect_uris":["https://claude.ai/cb"],"token_endpoint_auth_method":"private_key_jwt"}`},
		{name: "client secret only", doc: `{"client_id":"` + testClientID + `","redirect_uris":["https://claude.ai/cb"],"token_endpoint_auth_method":"client_secret_basic"}`},
		{name: "no redirect", doc: `{"client_id":"` + testClientID + `"}`},
		{name: "plain http redirect", doc: `{"client_id":"` + testClientID + `","redirect_uris":["http://claude.ai/cb"]}`},
		{name: "not json", doc: `<html>`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseClientMetadata(testClientID, "claude.ai", []byte(tt.doc))
			if (err == nil) != tt.ok {
				t.Errorf("parseClientMetadata = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

func TestClientAllowsRedirect(t *testing.T) {
	client := oauthClient{RedirectURIs: []string{testRedirectURI, "http://localhost/callback", "http://127.0.0.1/callback"}}
	for uri, want := range map[string]bool{
		testRedirectURI:                     true,
		testRedirectURI + "?x=1":            false,
		"http://localhost:53682/callback":   true,
		"http://127.0.0.1:9000/callback":    true,
		"http://localhost:53682/other":      false,
		"http://127.0.0.1.evil.example/cb":  false,
		"https://claude.ai/api/mcp/auth_cb": false,
	} {
		if got := client.allowsRedirect(uri); got != want {
			t.Errorf("allowsRedirect(%q) = %v, want %v", uri, got, want)
		}
	}
}

func TestPublicAddressOnly(t *testing.T) {
	for addr, ok := range map[string]bool{
		"93.184.216.34:443":  true,
		"127.0.0.1:443":      false,
		"10.0.0.5:443":       false,
		"192.168.1.1:443":    false,
		"169.254.169.254:80": false,
		"100.100.1.1:443":    false,
		"[::1]:443":          false,
		"[fd00::1]:443":      false,
		"[2606:4700::1]:443": true,
	} {
		if err := publicAddressOnly("tcp", addr, nil); (err == nil) != ok {
			t.Errorf("publicAddressOnly(%s) = %v, want ok %v", addr, err, ok)
		}
	}
}

func TestClientResolverOnlyFetchesAllowedHosts(t *testing.T) {
	fetched := 0
	r := newClientResolver([]string{"claude.ai"}, func(context.Context, string) ([]byte, error) {
		fetched++
		return []byte(testClientMetadata), nil
	})
	now := time.Now()
	for _, id := range []string{"https://evil.example/meta.json", "https://claude.ai/", "ftp://claude.ai/x"} {
		if _, err := r.resolve(context.Background(), id, now); err == nil {
			t.Errorf("resolve(%q) succeeded", id)
		}
	}
	if fetched != 0 {
		t.Errorf("fetched %d documents for refused client IDs", fetched)
	}
	if _, err := r.resolve(context.Background(), testClientID, now); err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if _, err := r.resolve(context.Background(), testClientID, now.Add(clientCacheTTL)); err != nil || fetched != 2 {
		t.Errorf("resolve after the cache lapsed = %v with %d fetches; want a refetch", err, fetched)
	}
	r.fetch = func(context.Context, string) ([]byte, error) { return nil, errors.New("host down") }
	if _, err := r.resolve(context.Background(), testClientID, now.Add(2*clientCacheTTL)); err != nil {
		t.Errorf("resolve while the host is down = %v; want the stale copy", err)
	}
	if _, err := r.resolve(context.Background(), testClientID, now.Add(2*clientCacheTTL+clientStaleTTL+time.Minute)); err == nil {
		t.Error("resolve a day after the last fetch succeeded with the host down")
	}
}

func TestAgentsPageListsAndDisconnectsApps(t *testing.T) {
	h, routes, _ := newOAuthTestHandler(t)
	for range 2 {
		code := consent(t, routes, "allow").Query().Get("code")
		if status, body := tokenRequest(t, routes, url.Values{
			"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {testCodeVerifier},
			"client_id": {testClientID}, "redirect_uri": {testRedirectURI},
		}); status != http.StatusOK {
			t.Fatalf("code exchange = %d %v", status, body)
		}
	}

	rec := httptest.NewRecorder()
	h.handleAgents(rec, authenticatedTestRequest(http.MethodGet, "/ui/api/agents", nil))
	page := decodeEnvelope[agentsView](t, rec).Data
	if page.ServerURL != testPublicURL+mcpPath || len(page.Apps) != 1 || page.Apps[0].Name != "Claude" || page.Apps[0].Host != "claude.ai" {
		t.Fatalf("agents page = %+v; want the server URL and Claude listed once", page)
	}
	if len(page.Tokens) != 0 {
		t.Errorf("agents page lists the app's access tokens as personal tokens: %+v", page.Tokens)
	}

	rec = postAgents(h, url.Values{"action": {"disconnect"}, "client_id": {testClientID}})
	if page := decodeEnvelope[agentsView](t, rec).Data; rec.Code != http.StatusOK || len(page.Apps) != 0 {
		t.Fatalf("disconnect = %d %+v; want no apps left", rec.Code, page)
	}
	if rec := postAgents(h, url.Values{"action": {"disconnect"}, "client_id": {testClientID}}); rec.Code != http.StatusNotFound {
		t.Errorf("second disconnect = %d, want 404", rec.Code)
	}
}

func TestAgentsDisconnectNeedsOAuth(t *testing.T) {
	h, _ := newAgentsTestHandler(t)
	if rec := postAgents(h, url.Values{"action": {"disconnect"}, "client_id": {testClientID}}); rec.Code != http.StatusBadRequest {
		t.Errorf("disconnect without OAuth = %d, want 400", rec.Code)
	}
}
