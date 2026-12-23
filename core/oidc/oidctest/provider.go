// Package oidctest runs an OpenID Connect provider on this machine, for tests.
package oidctest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"
)

const (
	// ClientID and ClientSecret are the only client the provider knows.
	ClientID     = "test-client"
	ClientSecret = "test-secret"
)

// Provider signs in whoever Subject and Email name, without asking.
type Provider struct {
	*httptest.Server
	Subject string
	Email   string
	// Edit changes the ID token's claims before it is sent.
	Edit func(claims map[string]any)
	// PostSecret makes the provider take the client secret in the form only.
	PostSecret bool

	mu    sync.Mutex
	codes map[string]url.Values
}

// New starts a provider that stops with the test.
func New(t *testing.T) *Provider {
	t.Helper()
	p := &Provider{Subject: "subject-1", Email: "learner@example.com", codes: map[string]url.Values{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		config := map[string]any{
			"issuer":                 p.URL,
			"authorization_endpoint": p.URL + "/authorize",
			"token_endpoint":         p.URL + "/token",
		}
		if p.PostSecret {
			config["token_endpoint_auth_methods_supported"] = []string{"client_secret_post"}
		}
		writeJSON(w, http.StatusOK, config)
	})
	mux.HandleFunc("POST /token", p.token)
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

// SignIn plays the person approving the sign-in at authURL. It returns the
// address the provider sends the browser back to.
func (p *Provider) SignIn(t *testing.T, authURL string) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	asked := u.Query()
	if asked.Get("client_id") != ClientID || asked.Get("response_type") != "code" {
		t.Fatalf("authorization request = %v", asked)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	code := "code-" + asked.Get("state")
	p.codes[code] = asked
	return asked.Get("redirect_uri") + "?" + url.Values{"code": {code}, "state": {asked.Get("state")}}.Encode()
}

func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	id, secret, basic := r.BasicAuth()
	if p.PostSecret {
		id, secret, basic = r.FormValue("client_id"), r.FormValue("client_secret"), true
	}
	if !basic || id != ClientID || secret != ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	p.mu.Lock()
	asked, ok := p.codes[r.FormValue("code")]
	delete(p.codes, r.FormValue("code"))
	p.mu.Unlock()
	challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
	if !ok || asked.Get("redirect_uri") != r.FormValue("redirect_uri") || asked.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(challenge[:]) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	claims := map[string]any{
		"iss": p.URL, "aud": ClientID, "sub": p.Subject, "email": p.Email,
		"nonce": asked.Get("nonce"), "exp": time.Now().Add(time.Hour).Unix(),
	}
	if p.Edit != nil {
		p.Edit(claims)
	}
	payload, _ := json.Marshal(claims)
	writeJSON(w, http.StatusOK, map[string]any{"id_token": "e30." + base64.RawURLEncoding.EncodeToString(payload) + ".sig"})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
