// Package oidc signs people in with an OpenID Connect provider, using the
// authorization code flow with PKCE.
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
	discoveryPath  = "/.well-known/openid-configuration"
	metadataTTL    = 24 * time.Hour
	responseLimit  = 1 << 20
	requestTimeout = 10 * time.Second
	clockSkew      = 2 * time.Minute
)

var ErrInvalidToken = errors.New("oidc: invalid ID token")

type Config struct {
	Issuer       string
	ClientID     string
	ClientSecret string
	RedirectURL  string
}

// Provider reads its endpoints on first use, so a provider that is down does not keep
// the app from starting.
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

// Attempt is one sign-in under way. The caller keeps it where only the browser that
// started the sign-in can present it again.
type Attempt struct {
	State    string
	Nonce    string
	Verifier string
}

type Identity struct {
	Issuer string
	// Subject identifies the person at Issuer and never changes, unlike Email.
	Subject string
	Email   string
	// EmailVerified is false when anyone could have typed that address.
	EmailVerified bool
}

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
	// why: redirects are refused because a redirect could carry the client secret or authorization code to another host
	client := &http.Client{
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &Provider{cfg: cfg, client: client, now: time.Now}, nil
}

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

func NewAttempt() Attempt {
	// why: PKCE requires a verifier of at least 43 characters; one rand.Text() is shorter
	return Attempt{State: rand.Text(), Nonce: rand.Text(), Verifier: rand.Text() + rand.Text()}
}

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
		"prompt":                "select_account",
	} {
		query.Set(key, value)
	}
	u.RawQuery = query.Encode()
	return u.String(), nil
}

// Exchange expects the caller to have matched the answer's state to a.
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

// why: OIDC Core 3.1.3.7 lets a confidential client trust an ID token fetched over TLS from the token endpoint instead of verifying its signature; never accept one relayed through the browser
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
		ExpiresAt       float64  `json:"exp"`
		Nonce           string   `json:"nonce"`
		Email           string   `json:"email"`
		EmailVerified   any      `json:"email_verified"`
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

func googleIssuer(claimed, issuer string) bool {
	return issuer == "https://accounts.google.com" && claimed == "accounts.google.com"
}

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
		var problem struct {
			Code string `json:"error"`
		}
		_ = json.Unmarshal(body, &problem)
		return fmt.Errorf("%s answered %d %q", req.URL.Host, resp.StatusCode, problem.Code)
	}
	return json.Unmarshal(body, into)
}
