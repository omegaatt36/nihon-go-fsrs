// Package oidc signs people in with an OpenID Connect provider such as Google,
// using the authorization code flow with PKCE.
//
// It is a confidential client that takes the ID token only from the provider's
// token endpoint over TLS. OpenID Connect Core 3.1.3.7 lets such a client rely
// on TLS instead of checking the token's signature, so this package never
// accepts an ID token that came through the browser.
package oidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	discoveryPath = "/.well-known/openid-configuration"
	// metadataTTL is how long a provider's endpoints are used before they are
	// read again.
	metadataTTL = 24 * time.Hour
	// responseLimit bounds what a provider may answer; real answers are a few
	// kilobytes.
	responseLimit  = 1 << 20
	requestTimeout = 10 * time.Second
	// clockSkew is how far the provider's clock may differ from this one.
	clockSkew = 2 * time.Minute
)

// ErrInvalidToken means the provider answered with an ID token that is not for
// this client or this sign-in.
var ErrInvalidToken = errors.New("oidc: invalid ID token")

// Config names a provider and this app's client there.
type Config struct {
	// Issuer is the provider's URL, such as https://accounts.google.com.
	Issuer       string
	ClientID     string
	ClientSecret string
	// RedirectURL is where the provider sends the browser back to. It must be
	// registered with the provider exactly.
	RedirectURL string
}

// Provider is one OpenID Connect provider. Its endpoints are read on first use,
// so a provider that is down does not keep the app from starting.
type Provider struct {
	cfg    Config
	client *http.Client
	now    func() time.Time

	mu        sync.Mutex
	metadata  metadata
	expiresAt time.Time
}

type metadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
}

// Attempt is one sign-in under way. The caller keeps it where only the browser
// that started the sign-in can present it again.
type Attempt struct {
	// State ties the provider's answer to the browser that asked.
	State string
	// Nonce ties the ID token to this attempt.
	Nonce string
	// Verifier is the PKCE secret that makes a stolen code useless.
	Verifier string
}

// Identity is who the provider says signed in.
type Identity struct {
	Issuer string
	// Subject identifies the person at Issuer and never changes, unlike Email.
	Subject string
	// Email is for people to recognize the identity by; it may be empty.
	Email string
	// EmailVerified says the provider checked that Email is theirs. Without
	// it, anyone may have typed that address.
	EmailVerified bool
}

// New checks cfg without contacting the provider.
func New(cfg Config) (*Provider, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, errors.New("oidc: client ID and client secret are both needed")
	}
	if err := checkEndpoint(cfg.Issuer); err != nil {
		return nil, fmt.Errorf("oidc: issuer: %w", err)
	}
	if err := checkEndpoint(cfg.RedirectURL); err != nil {
		return nil, fmt.Errorf("oidc: redirect URL: %w", err)
	}
	client := &http.Client{
		Timeout: requestTimeout,
		// A redirect could carry the client secret or the code elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Provider{cfg: cfg, client: client, now: time.Now}, nil
}

// checkEndpoint requires HTTPS, which the whole flow rests on, except to this
// machine for local testing.
func checkEndpoint(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return fmt.Errorf("%q must be an absolute URL", raw)
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !isLoopback(u.Hostname())) {
		return fmt.Errorf("%q must use https", raw)
	}
	return nil
}

func isLoopback(host string) bool {
	addr, err := netip.ParseAddr(host)
	return host == "localhost" || err == nil && addr.IsLoopback()
}

// NewAttempt starts a sign-in with fresh secrets.
func NewAttempt() Attempt {
	// PKCE asks for at least 43 characters, more than one Text gives.
	return Attempt{State: rand.Text(), Nonce: rand.Text(), Verifier: rand.Text() + rand.Text()}
}

// AuthURL is the provider's page to send the browser to.
func (p *Provider) AuthURL(ctx context.Context, a Attempt) (string, error) {
	meta, err := p.discover(ctx)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(meta.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("oidc: authorization endpoint: %w", err)
	}
	challenge := sha256.Sum256([]byte(a.Verifier))
	query := u.Query()
	for key, value := range map[string]string{
		"response_type":         "code",
		"client_id":             p.cfg.ClientID,
		"redirect_uri":          p.cfg.RedirectURL,
		"scope":                 "openid email",
		"state":                 a.State,
		"nonce":                 a.Nonce,
		"code_challenge":        base64.RawURLEncoding.EncodeToString(challenge[:]),
		"code_challenge_method": "S256",
		// Someone with several accounts chooses which one each time.
		"prompt": "select_account",
	} {
		query.Set(key, value)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// Exchange trades the code the provider sent back for the identity behind it.
// The caller has already matched the answer's state to a.
func (p *Provider) Exchange(ctx context.Context, code string, a Attempt) (Identity, error) {
	meta, err := p.discover(ctx)
	if err != nil {
		return Identity{}, err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {p.cfg.RedirectURL},
		"code_verifier": {a.Verifier},
	}
	// client_secret_basic is the default a provider has to name nothing for.
	basic := len(meta.TokenAuthMethods) == 0 || slices.Contains(meta.TokenAuthMethods, "client_secret_basic")
	if !basic {
		form.Set("client_id", p.cfg.ClientID)
		form.Set("client_secret", p.cfg.ClientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, meta.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Identity{}, fmt.Errorf("oidc: token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if basic {
		req.SetBasicAuth(url.QueryEscape(p.cfg.ClientID), url.QueryEscape(p.cfg.ClientSecret))
	}
	var answer struct {
		IDToken string `json:"id_token"`
	}
	if err := p.fetch(req, &answer); err != nil {
		return Identity{}, fmt.Errorf("oidc: exchange code: %w", err)
	}
	return p.identity(answer.IDToken, meta.Issuer, a.Nonce)
}

// identity checks the claims of an ID token fresh from the token endpoint.
func (p *Provider) identity(token, issuer, nonce string) (Identity, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return Identity{}, fmt.Errorf("%w: not a JWT", ErrInvalidToken)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Identity{}, fmt.Errorf("%w: payload: %w", ErrInvalidToken, err)
	}
	var claims struct {
		Issuer          string   `json:"iss"`
		Subject         string   `json:"sub"`
		Audience        audience `json:"aud"`
		AuthorizedParty string   `json:"azp"`
		// NumericDate allows fractions.
		ExpiresAt float64 `json:"exp"`
		Nonce     string  `json:"nonce"`
		Email     string  `json:"email"`
		// Some providers send this as a string.
		EmailVerified any `json:"email_verified"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Identity{}, fmt.Errorf("%w: claims: %w", ErrInvalidToken, err)
	}
	switch {
	case claims.Issuer != issuer && !googleIssuer(claims.Issuer, issuer):
		return Identity{}, fmt.Errorf("%w: issued by %q", ErrInvalidToken, claims.Issuer)
	case !slices.Contains(claims.Audience, p.cfg.ClientID):
		return Identity{}, fmt.Errorf("%w: for another client", ErrInvalidToken)
	case (claims.AuthorizedParty != "" || len(claims.Audience) > 1) && claims.AuthorizedParty != p.cfg.ClientID:
		return Identity{}, fmt.Errorf("%w: issued to another client", ErrInvalidToken)
	case p.now().Add(-clockSkew).After(time.Unix(int64(claims.ExpiresAt), 0)):
		return Identity{}, fmt.Errorf("%w: expired", ErrInvalidToken)
	case nonce == "" || claims.Nonce != nonce:
		return Identity{}, fmt.Errorf("%w: for another sign-in", ErrInvalidToken)
	case claims.Subject == "":
		return Identity{}, fmt.Errorf("%w: no subject", ErrInvalidToken)
	}
	return Identity{Issuer: issuer, Subject: claims.Subject, Email: claims.Email, EmailVerified: claims.EmailVerified == true || claims.EmailVerified == "true"}, nil
}

// googleIssuer accepts the older spelling Google documents for its own tokens.
func googleIssuer(claimed, issuer string) bool {
	return issuer == "https://accounts.google.com" && claimed == "accounts.google.com"
}

// audience is one client or a list of them.
type audience []string

func (a *audience) UnmarshalJSON(data []byte) error {
	var one string
	if json.Unmarshal(data, &one) == nil {
		*a = audience{one}
		return nil
	}
	return json.Unmarshal(data, (*[]string)(a))
}

func (p *Provider) discover(ctx context.Context) (metadata, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.now().Before(p.expiresAt) {
		return p.metadata, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(p.cfg.Issuer, "/")+discoveryPath, http.NoBody)
	if err != nil {
		return metadata{}, fmt.Errorf("oidc: discovery request: %w", err)
	}
	var meta metadata
	if err := p.fetch(req, &meta); err != nil {
		return metadata{}, fmt.Errorf("oidc: read provider configuration: %w", err)
	}
	if meta.Issuer != p.cfg.Issuer {
		return metadata{}, fmt.Errorf("oidc: provider calls itself %q, not %q", meta.Issuer, p.cfg.Issuer)
	}
	for _, endpoint := range []string{meta.AuthorizationEndpoint, meta.TokenEndpoint} {
		if err := checkEndpoint(endpoint); err != nil {
			return metadata{}, fmt.Errorf("oidc: provider endpoint: %w", err)
		}
	}
	p.metadata, p.expiresAt = meta, p.now().Add(metadataTTL)
	return meta, nil
}

func (p *Provider) fetch(req *http.Request, into any) error {
	req.Header.Set("Accept", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, responseLimit))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		// The provider's error code says what to fix, such as invalid_client.
		var problem struct {
			Code string `json:"error"`
		}
		_ = json.Unmarshal(body, &problem)
		return fmt.Errorf("%s answered %d %q", req.URL.Host, resp.StatusCode, problem.Code)
	}
	return json.Unmarshal(body, into)
}
