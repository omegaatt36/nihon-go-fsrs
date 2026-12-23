package oidc_test

import (
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/oidc"
	"github.com/omegaatt36/nihon-go-fsrs/core/oidc/oidctest"
)

const redirectURL = "http://localhost:7003/ui/auth/callback"

func newProvider(t *testing.T, server *oidctest.Provider, secret string) *oidc.Provider {
	t.Helper()
	p, err := oidc.New(oidc.Config{Issuer: server.URL, ClientID: oidctest.ClientID, ClientSecret: secret, RedirectURL: redirectURL})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// approve starts a sign-in and returns the code the provider answers with.
func approve(t *testing.T, server *oidctest.Provider, p *oidc.Provider, a oidc.Attempt) string {
	t.Helper()
	authURL, err := p.AuthURL(t.Context(), a)
	if err != nil {
		t.Fatal(err)
	}
	back, err := url.Parse(server.SignIn(t, authURL))
	if err != nil {
		t.Fatal(err)
	}
	if back.Query().Get("state") != a.State {
		t.Fatalf("state = %q, want %q", back.Query().Get("state"), a.State)
	}
	return back.Query().Get("code")
}

func TestExchangeReturnsWhoSignedIn(t *testing.T) {
	for _, postSecret := range []bool{false, true} {
		server := oidctest.New(t)
		server.PostSecret = postSecret
		p := newProvider(t, server, oidctest.ClientSecret)
		a := oidc.NewAttempt()
		got, err := p.Exchange(t.Context(), approve(t, server, p, a), a)
		if err != nil {
			t.Fatalf("post secret %v: %v", postSecret, err)
		}
		if want := (oidc.Identity{Issuer: server.URL, Subject: "subject-1", Email: "learner@example.com"}); got != want {
			t.Errorf("post secret %v: identity = %+v, want %+v", postSecret, got, want)
		}
	}
}

func TestExchangeReportsVerifiedEmailOnly(t *testing.T) {
	for _, tc := range []struct {
		claim any
		want  bool
	}{{true, true}, {"true", true}, {false, false}, {"false", false}, {1, false}, {nil, false}} {
		server := oidctest.New(t)
		server.Edit = func(claims map[string]any) { claims["email_verified"] = tc.claim }
		p := newProvider(t, server, oidctest.ClientSecret)
		a := oidc.NewAttempt()
		got, err := p.Exchange(t.Context(), approve(t, server, p, a), a)
		if err != nil {
			t.Fatalf("email_verified %v: %v", tc.claim, err)
		}
		if got.EmailVerified != tc.want {
			t.Errorf("email_verified %#v: EmailVerified = %v, want %v", tc.claim, got.EmailVerified, tc.want)
		}
	}
}

func TestExchangeRefusesTokensNotMeantForThisSignIn(t *testing.T) {
	tests := []struct {
		name string
		edit func(claims map[string]any)
		ok   bool
	}{
		{name: "untouched", edit: func(map[string]any) {}, ok: true},
		{name: "several audiences, issued to us", edit: func(c map[string]any) {
			c["aud"], c["azp"] = []string{oidctest.ClientID, "other"}, oidctest.ClientID
		}, ok: true},
		{name: "expired within the clock skew", edit: func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() }, ok: true},
		{name: "another issuer", edit: func(c map[string]any) { c["iss"] = "https://example.com" }},
		{name: "another client", edit: func(c map[string]any) { c["aud"] = "other" }},
		{name: "several audiences, issued to nobody in particular", edit: func(c map[string]any) { c["aud"] = []string{oidctest.ClientID, "other"} }},
		{name: "issued to another client", edit: func(c map[string]any) { c["azp"] = "other" }},
		{name: "expired", edit: func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }},
		{name: "no expiry", edit: func(c map[string]any) { delete(c, "exp") }},
		{name: "another sign-in", edit: func(c map[string]any) { c["nonce"] = "other" }},
		{name: "no nonce", edit: func(c map[string]any) { delete(c, "nonce") }},
		{name: "no subject", edit: func(c map[string]any) { delete(c, "sub") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := oidctest.New(t)
			server.Edit = tt.edit
			p := newProvider(t, server, oidctest.ClientSecret)
			a := oidc.NewAttempt()
			_, err := p.Exchange(t.Context(), approve(t, server, p, a), a)
			if tt.ok && err != nil {
				t.Fatalf("Exchange() = %v, want success", err)
			}
			if !tt.ok && !errors.Is(err, oidc.ErrInvalidToken) {
				t.Fatalf("Exchange() = %v, want ErrInvalidToken", err)
			}
		})
	}
}

func TestExchangeFailsWithoutTheRightSecrets(t *testing.T) {
	server := oidctest.New(t)
	p := newProvider(t, server, oidctest.ClientSecret)
	a := oidc.NewAttempt()
	code := approve(t, server, p, a)

	if _, err := newProvider(t, server, "wrong").Exchange(t.Context(), code, a); err == nil {
		t.Error("a wrong client secret was accepted")
	}
	stolen := oidc.NewAttempt()
	stolen.Nonce = a.Nonce
	if _, err := p.Exchange(t.Context(), code, stolen); err == nil {
		t.Error("a code was accepted without its PKCE verifier")
	}
}

func TestNewRefusesUnsafeSettings(t *testing.T) {
	good := oidc.Config{Issuer: "https://accounts.google.com", ClientID: "id", ClientSecret: "secret", RedirectURL: "https://example.com/callback"}
	if _, err := oidc.New(good); err != nil {
		t.Fatalf("New(%+v) = %v", good, err)
	}
	for name, edit := range map[string]func(*oidc.Config){
		"no client ID":        func(c *oidc.Config) { c.ClientID = "" },
		"no client secret":    func(c *oidc.Config) { c.ClientSecret = "" },
		"no issuer":           func(c *oidc.Config) { c.Issuer = "" },
		"plain HTTP issuer":   func(c *oidc.Config) { c.Issuer = "http://accounts.example.com" },
		"plain HTTP redirect": func(c *oidc.Config) { c.RedirectURL = "http://example.com/callback" },
	} {
		cfg := good
		edit(&cfg)
		if _, err := oidc.New(cfg); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
