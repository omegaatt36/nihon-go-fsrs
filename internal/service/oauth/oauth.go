// Package oauth lets an AI app sign in to read a learner's progress, as an
// OAuth 2.1 authorization server for public clients: authorization codes with
// PKCE (S256 only), short-lived access tokens, and refresh tokens that rotate
// on every use. Clients are identified by the URL of their client metadata
// document; resolving and trusting that URL is the caller's job.
package oauth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

const (
	// CodeTTL is how long an authorization code waits to be exchanged.
	CodeTTL = time.Minute
	// AccessTTL is how long an access token lives.
	AccessTTL = time.Hour
	// RefreshTTL is how long a grant lives without use; every refresh
	// restarts it.
	RefreshTTL = 30 * 24 * time.Hour
	// RefreshPrefix starts every refresh token, so one pasted somewhere it
	// should not be is easy to recognize.
	RefreshPrefix = "ngr_"

	// maxPendingCodes bounds the codes held in memory, so a flood of
	// consents cannot exhaust it.
	maxPendingCodes = 1000
)

var (
	// ErrInvalidRequest means a parameter is missing or malformed.
	ErrInvalidRequest = errors.New("invalid request")
	// ErrInvalidGrant means the code or refresh token is unknown, expired,
	// already used, or was issued to another client or redirect URI, or the
	// PKCE verifier does not match.
	ErrInvalidGrant = errors.New("invalid grant")
	// ErrInvalidScope means a requested scope is not offered.
	ErrInvalidScope = errors.New("invalid scope")
	// ErrInvalidTarget means the resource is not this server's MCP endpoint.
	ErrInvalidTarget = errors.New("invalid target")
	// ErrBusy means too many codes are waiting to be exchanged.
	ErrBusy = errors.New("too many pending authorizations")
	// ErrGuest means a guest account tried to authorize an app; guests are
	// short-lived and shared, so they never do.
	ErrGuest = errors.New("guests cannot authorize apps")
)

// GrantStore persists grants by the hash of their current refresh token.
type GrantStore interface {
	PutOAuthGrant(ctx context.Context, g domain.OAuthGrant, refreshHash string) error
	OAuthGrantByRefresh(ctx context.Context, refreshHash string) (domain.OAuthGrant, bool, error)
	RotateOAuthGrant(ctx context.Context, id, oldHash, newHash string, expiresAt, usedAt time.Time) (bool, error)
	OAuthGrants(ctx context.Context, userID int64) ([]domain.OAuthGrant, error)
	DeleteOAuthGrant(ctx context.Context, id string) error
	DeleteClientOAuthGrants(ctx context.Context, userID int64, clientID string) (bool, error)
	PurgeOAuthGrants(ctx context.Context, now time.Time) error
}

// Tokens issues and revokes the access tokens a grant hands out.
type Tokens interface {
	Issue(ctx context.Context, req accesstoken.IssueRequest, now time.Time) (accesstoken.Issued, error)
	RevokeSecret(ctx context.Context, secret string) (domain.AccessToken, bool, error)
	RevokeClient(ctx context.Context, userID int64, clientID string) error
}

// Service runs the authorization code and refresh token grants.
type Service struct {
	grants   GrantStore
	tokens   Tokens
	resource string

	mu    sync.Mutex
	codes map[string]pendingCode
}

type pendingCode struct {
	userID      int64
	clientID    string
	clientName  string
	redirectURI string
	challenge   string
	scope       string
	expiresAt   time.Time
}

// New builds a Service whose tokens are for the MCP endpoint at resource.
func New(grants GrantStore, tokens Tokens, resource string) (*Service, error) {
	if grants == nil || tokens == nil {
		return nil, errors.New("oauth needs a grant store and tokens")
	}
	if u, err := url.Parse(resource); err != nil || !u.IsAbs() {
		return nil, fmt.Errorf("oauth resource %q must be an absolute URL", resource)
	}
	return &Service{grants: grants, tokens: tokens, resource: resource, codes: map[string]pendingCode{}}, nil
}

// Resource is the MCP endpoint the service's tokens are for.
func (s *Service) Resource() string { return s.resource }

// Scopes lists the scopes the service offers, in the order a granted scope
// names them.
var Scopes = []string{domain.ScopeProgressRead, domain.ScopeCardsSuggest}

// CheckScope returns the scope a request gets, ErrInvalidScope when it names
// one the service does not offer. Every grant reads progress, so
// progress:read is always included, also when nothing is asked for; a
// request may add cards:suggest.
func CheckScope(scope string) (string, error) {
	asked := strings.Fields(scope)
	for _, f := range asked {
		if !slices.Contains(Scopes, f) {
			return "", ErrInvalidScope
		}
	}
	granted := []string{domain.ScopeProgressRead}
	if slices.Contains(asked, domain.ScopeCardsSuggest) {
		granted = append(granted, domain.ScopeCardsSuggest)
	}
	return strings.Join(granted, " "), nil
}

// NarrowScope drops cards:suggest from scope when the learner did not allow
// it on the consent page.
func NarrowScope(scope string, allowSuggest bool) string {
	if allowSuggest {
		return scope
	}
	return strings.Join(slices.DeleteFunc(strings.Fields(scope), func(f string) bool { return f == domain.ScopeCardsSuggest }), " ")
}

// CheckResource reports ErrInvalidTarget unless resource is empty or names
// the service's MCP endpoint. A trailing slash is ignored.
func (s *Service) CheckResource(resource string) error {
	if resource == "" || strings.TrimSuffix(resource, "/") == strings.TrimSuffix(s.resource, "/") {
		return nil
	}
	return ErrInvalidTarget
}

// AuthorizeRequest is a learner's consent to one client's request.
type AuthorizeRequest struct {
	UserID      int64
	ClientID    string
	ClientName  string
	RedirectURI string
	// CodeChallenge is the S256 PKCE challenge.
	CodeChallenge string
	Scope         string
	Resource      string
}

// Authorize records the learner's consent and returns the code the client
// exchanges for tokens.
func (s *Service) Authorize(req AuthorizeRequest, now time.Time) (string, error) {
	if req.UserID < 0 {
		return "", ErrGuest
	}
	if req.ClientID == "" || req.RedirectURI == "" || !validChallenge(req.CodeChallenge) {
		return "", ErrInvalidRequest
	}
	scope, err := CheckScope(req.Scope)
	if err != nil {
		return "", err
	}
	if err := s.CheckResource(req.Resource); err != nil {
		return "", err
	}
	code, err := randomString(32)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.codes) >= maxPendingCodes {
		for k, c := range s.codes {
			if !now.Before(c.expiresAt) {
				delete(s.codes, k)
			}
		}
		if len(s.codes) >= maxPendingCodes {
			return "", ErrBusy
		}
	}
	s.codes[code] = pendingCode{
		userID: req.UserID, clientID: req.ClientID, clientName: req.ClientName, redirectURI: req.RedirectURI,
		challenge: req.CodeChallenge, scope: scope, expiresAt: now.Add(CodeTTL),
	}
	return code, nil
}

// TokenSet is what a token request returns.
type TokenSet struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
	Scope        string
}

// ExchangeRequest trades an authorization code for tokens.
type ExchangeRequest struct {
	Code         string
	CodeVerifier string
	ClientID     string
	RedirectURI  string
	Resource     string
}

// Exchange redeems an authorization code. A code works once: even a failed
// attempt uses it up, so a stolen code cannot be retried.
func (s *Service) Exchange(ctx context.Context, req ExchangeRequest, now time.Time) (TokenSet, error) {
	if req.Code == "" || req.CodeVerifier == "" || req.ClientID == "" {
		return TokenSet{}, ErrInvalidRequest
	}
	if err := s.CheckResource(req.Resource); err != nil {
		return TokenSet{}, err
	}
	s.mu.Lock()
	pending, ok := s.codes[req.Code]
	delete(s.codes, req.Code)
	s.mu.Unlock()
	if !ok || !now.Before(pending.expiresAt) || pending.clientID != req.ClientID || pending.redirectURI != req.RedirectURI {
		return TokenSet{}, ErrInvalidGrant
	}
	if !verifierMatches(req.CodeVerifier, pending.challenge) {
		return TokenSet{}, ErrInvalidGrant
	}
	refresh, err := randomString(32)
	if err != nil {
		return TokenSet{}, err
	}
	refresh = RefreshPrefix + refresh
	id, err := randomHex(8)
	if err != nil {
		return TokenSet{}, err
	}
	at := now.UTC().Truncate(time.Second)
	grant := domain.OAuthGrant{
		ID: id, UserID: pending.userID, ClientID: pending.clientID, ClientName: displayName(pending.clientName, pending.clientID),
		Scope: pending.scope, Resource: s.resource, CreatedAt: at, ExpiresAt: at.Add(RefreshTTL), LastUsedAt: at,
	}
	if err := s.grants.PutOAuthGrant(ctx, grant, accesstoken.Hash(refresh)); err != nil {
		return TokenSet{}, fmt.Errorf("store oauth grant: %w", err)
	}
	access, err := s.issueAccess(ctx, grant, now)
	if err != nil {
		return TokenSet{}, err
	}
	return TokenSet{AccessToken: access, RefreshToken: refresh, ExpiresIn: AccessTTL, Scope: grant.Scope}, nil
}

// RefreshRequest trades a refresh token for a new access token.
type RefreshRequest struct {
	RefreshToken string
	ClientID     string
	Scope        string
	Resource     string
}

// Refresh issues a new access token and replaces the refresh token; the old
// refresh token stops working.
func (s *Service) Refresh(ctx context.Context, req RefreshRequest, now time.Time) (TokenSet, error) {
	if req.RefreshToken == "" || req.ClientID == "" {
		return TokenSet{}, ErrInvalidRequest
	}
	if err := s.CheckResource(req.Resource); err != nil {
		return TokenSet{}, err
	}
	if _, err := CheckScope(req.Scope); err != nil {
		return TokenSet{}, err
	}
	oldHash := accesstoken.Hash(req.RefreshToken)
	grant, ok, err := s.grants.OAuthGrantByRefresh(ctx, oldHash)
	if err != nil {
		return TokenSet{}, fmt.Errorf("look up oauth grant: %w", err)
	}
	if !ok || grant.Expired(now) || grant.ClientID != req.ClientID {
		return TokenSet{}, ErrInvalidGrant
	}
	// A refresh may ask for less than the learner allowed, never for more
	// (RFC 6749 section 6). Some clients repeat the scope they first asked
	// for, so what the learner did not allow is left out rather than
	// refused. The grant itself keeps its scope.
	issueFor := grant
	if req.Scope != "" {
		asked, _ := CheckScope(req.Scope)
		issueFor.Scope = strings.Join(slices.DeleteFunc(strings.Fields(asked), func(f string) bool {
			return !accesstoken.HasScope(grant.Scope, f)
		}), " ")
	}
	refresh, err := randomString(32)
	if err != nil {
		return TokenSet{}, err
	}
	refresh = RefreshPrefix + refresh
	at := now.UTC().Truncate(time.Second)
	rotated, err := s.grants.RotateOAuthGrant(ctx, grant.ID, oldHash, accesstoken.Hash(refresh), at.Add(RefreshTTL), at)
	if err != nil {
		return TokenSet{}, fmt.Errorf("rotate oauth grant: %w", err)
	}
	if !rotated {
		return TokenSet{}, ErrInvalidGrant
	}
	access, err := s.issueAccess(ctx, issueFor, now)
	if err != nil {
		return TokenSet{}, err
	}
	return TokenSet{AccessToken: access, RefreshToken: refresh, ExpiresIn: AccessTTL, Scope: issueFor.Scope}, nil
}

// Revoke ends a refresh token's grant, with every access token the learner
// gave that client, or deletes a single access token. An unknown token is
// not an error, as RFC 7009 asks.
func (s *Service) Revoke(ctx context.Context, token, clientID string) error {
	if strings.HasPrefix(token, RefreshPrefix) {
		grant, ok, err := s.grants.OAuthGrantByRefresh(ctx, accesstoken.Hash(token))
		if err != nil {
			return fmt.Errorf("look up oauth grant: %w", err)
		}
		if !ok || grant.ClientID != clientID {
			return nil
		}
		if err := s.grants.DeleteOAuthGrant(ctx, grant.ID); err != nil {
			return fmt.Errorf("revoke oauth grant: %w", err)
		}
		return s.tokens.RevokeClient(ctx, grant.UserID, grant.ClientID)
	}
	if _, _, err := s.tokens.RevokeSecret(ctx, token); err != nil {
		return err
	}
	return nil
}

// Grants lists the learner's live grants, newest first.
func (s *Service) Grants(ctx context.Context, userID int64, now time.Time) ([]domain.OAuthGrant, error) {
	all, err := s.grants.OAuthGrants(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list oauth grants: %w", err)
	}
	var live []domain.OAuthGrant
	for _, g := range all {
		if !g.Expired(now) {
			live = append(live, g)
		}
	}
	return live, nil
}

// Disconnect ends every grant the learner gave clientID and its access
// tokens. It reports false when there was no grant.
func (s *Service) Disconnect(ctx context.Context, userID int64, clientID string) (bool, error) {
	deleted, err := s.grants.DeleteClientOAuthGrants(ctx, userID, clientID)
	if err != nil {
		return false, fmt.Errorf("disconnect oauth client: %w", err)
	}
	if err := s.tokens.RevokeClient(ctx, userID, clientID); err != nil {
		return false, err
	}
	return deleted, nil
}

// Forget voids the codes userID approved that no app has traded in yet. Their
// grants and tokens are the store's to delete.
func (s *Service) Forget(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.codes, func(_ string, c pendingCode) bool { return c.userID == userID })
}

// Purge deletes grants that lapsed at or before now and codes that expired.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	s.mu.Lock()
	for k, c := range s.codes {
		if !now.Before(c.expiresAt) {
			delete(s.codes, k)
		}
	}
	s.mu.Unlock()
	if err := s.grants.PurgeOAuthGrants(ctx, now); err != nil {
		return fmt.Errorf("purge oauth grants: %w", err)
	}
	return nil
}

func (s *Service) issueAccess(ctx context.Context, grant domain.OAuthGrant, now time.Time) (string, error) {
	issued, err := s.tokens.Issue(ctx, accesstoken.IssueRequest{
		UserID: grant.UserID, Name: grant.ClientName, Scope: grant.Scope, ClientID: grant.ClientID, TTL: AccessTTL,
	}, now)
	if err != nil {
		return "", fmt.Errorf("issue access token: %w", err)
	}
	return issued.Secret, nil
}

// displayName keeps a client's name within what an access token's name may
// hold, falling back to the host of its client ID.
func displayName(name, clientID string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		if u, err := url.Parse(clientID); err == nil {
			name = u.Host
		}
	}
	if utf8.RuneCountInString(name) > accesstoken.MaxNameLength {
		name = string([]rune(name)[:accesstoken.MaxNameLength])
	}
	if name == "" {
		name = "AI app"
	}
	return name
}

// validChallenge reports whether c could be an S256 challenge: the unpadded
// base64url of a SHA-256 digest.
func validChallenge(c string) bool {
	b, err := base64.RawURLEncoding.DecodeString(c)
	return err == nil && len(b) == sha256.Size
}

// verifierMatches checks a PKCE verifier (RFC 7636: 43 to 128 unreserved
// characters) against its S256 challenge.
func verifierMatches(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	for _, r := range verifier {
		if !unreserved(r) {
			return false
		}
	}
	sum := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
}

// unreserved reports whether r is an RFC 3986 unreserved character.
func unreserved(r rune) bool {
	return r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~", r)
}

func randomString(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func randomHex(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("read random bytes: %w", err)
	}
	return hex.EncodeToString(b), nil
}
