// Package oauth lets apps in with OAuth 2.1 for public clients: authorization codes with
// S256 PKCE, short access tokens and refresh tokens that change on each use. The caller
// serves the pages, checks who the client is and asks the learner for consent.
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

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
)

const (
	CodeTTL       = time.Minute
	AccessTTL     = time.Hour
	RefreshTTL    = 30 * 24 * time.Hour
	RefreshPrefix = "ngr_"

	maxPendingCodes = 1000
)

var (
	ErrInvalidRequest = errors.New("invalid request")
	ErrInvalidGrant   = errors.New("invalid grant")
	ErrInvalidScope   = errors.New("invalid scope")
	ErrInvalidTarget  = errors.New("invalid target")
	ErrBusy           = errors.New("too many pending authorizations")
	ErrGuest          = errors.New("guests cannot authorize apps")
)

// Grant is what a learner allowed one app, for as long as the app keeps refreshing it.
type Grant struct {
	ID         string
	UserID     int64
	ClientID   string
	ClientName string
	Scope      string
	Resource   string
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

func (g Grant) Expired(now time.Time) bool {
	return !now.Before(g.ExpiresAt)
}

// GrantStore keeps grants by the hash of their refresh token.
type GrantStore interface {
	PutOAuthGrant(ctx context.Context, g Grant, refreshHash string) error
	OAuthGrantByRefresh(ctx context.Context, refreshHash string) (Grant, bool, error)
	// RotateOAuthGrant reports false when oldHash is no longer the grant's, so a refresh
	// token works once.
	RotateOAuthGrant(ctx context.Context, id, oldHash, newHash string, expiresAt, usedAt time.Time) (bool, error)
	OAuthGrants(ctx context.Context, userID int64) ([]Grant, error)
	DeleteOAuthGrant(ctx context.Context, id string) error
	DeleteClientOAuthGrants(ctx context.Context, userID int64, clientID string) (bool, error)
	PurgeOAuthGrants(ctx context.Context, now time.Time) error
}

// Tokens issues the access tokens. An accesstoken.Service is one.
type Tokens interface {
	Issue(ctx context.Context, req accesstoken.IssueRequest, now time.Time) (accesstoken.Issued, error)
	RevokeSecret(ctx context.Context, secret string) (accesstoken.Token, bool, error)
	RevokeClient(ctx context.Context, userID int64, clientID string) error
}

// Service runs the token side of the flow. Codes stay in memory, so a restart within a
// minute of consent makes the app ask again.
type Service struct {
	grants   GrantStore
	tokens   Tokens
	resource string
	scopes   Scopes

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

// New takes in resource the address of the API that the tokens open.
func New(grants GrantStore, tokens Tokens, resource string, scopes Scopes) (*Service, error) {
	if grants == nil || tokens == nil {
		return nil, errors.New("oauth needs a grant store and tokens")
	}
	if u, err := url.Parse(resource); err != nil || !u.IsAbs() {
		return nil, fmt.Errorf("oauth resource %q must be an absolute URL", resource)
	}
	if len(scopes.Always) == 0 {
		return nil, errors.New("oauth needs a scope that every app gets")
	}
	return &Service{grants: grants, tokens: tokens, resource: resource, scopes: scopes, codes: map[string]pendingCode{}}, nil
}

func (s *Service) Resource() string { return s.resource }

// Scopes says what apps may be allowed to do.
type Scopes struct {
	// Always is granted to every app the learner lets in.
	Always []string
	// OnRequest is granted only to an app that asks for it.
	OnRequest []string
}

// All returns every scope, those granted to every app first.
func (s Scopes) All() []string { return slices.Concat(s.Always, s.OnRequest) }

// Grant returns the scope an app gets when it asks for scope, or ErrInvalidScope if it
// asks for one that does not exist.
func (s Scopes) Grant(scope string) (string, error) {
	asked := strings.Fields(scope)
	for _, f := range asked {
		if !slices.Contains(s.Always, f) && !slices.Contains(s.OnRequest, f) {
			return "", ErrInvalidScope
		}
	}
	granted := slices.Clone(s.Always)
	for _, f := range s.OnRequest {
		if slices.Contains(asked, f) {
			granted = append(granted, f)
		}
	}
	return strings.Join(granted, " "), nil
}

// Scopes returns the scopes given to New.
func (s *Service) Scopes() Scopes { return s.scopes }

// CheckResource returns ErrInvalidTarget for an API other than this one. An app may leave
// the resource out.
func (s *Service) CheckResource(resource string) error {
	if resource == "" || strings.TrimSuffix(resource, "/") == strings.TrimSuffix(s.resource, "/") {
		return nil
	}
	return ErrInvalidTarget
}

type AuthorizeRequest struct {
	UserID        int64
	ClientID      string
	ClientName    string
	RedirectURI   string
	CodeChallenge string
	Scope         string
	Resource      string
}

// Authorize returns a code for an app the learner has just let in. The caller has already
// checked the client and its redirect URI.
func (s *Service) Authorize(req AuthorizeRequest, now time.Time) (string, error) {
	if req.UserID < 0 {
		return "", ErrGuest
	}
	if req.ClientID == "" || req.RedirectURI == "" || !validChallenge(req.CodeChallenge) {
		return "", ErrInvalidRequest
	}
	scope, err := s.scopes.Grant(req.Scope)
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

type TokenSet struct {
	AccessToken  string
	RefreshToken string
	ExpiresIn    time.Duration
	Scope        string
}

type ExchangeRequest struct {
	Code         string
	CodeVerifier string
	ClientID     string
	RedirectURI  string
	Resource     string
}

// Exchange trades a code for tokens. A code works once, whatever the outcome.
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
	grant := Grant{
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

type RefreshRequest struct {
	RefreshToken string
	ClientID     string
	Scope        string
	Resource     string
}

// Refresh returns new tokens and makes the old refresh token useless.
func (s *Service) Refresh(ctx context.Context, req RefreshRequest, now time.Time) (TokenSet, error) {
	if req.RefreshToken == "" || req.ClientID == "" {
		return TokenSet{}, ErrInvalidRequest
	}
	if err := s.CheckResource(req.Resource); err != nil {
		return TokenSet{}, err
	}
	if _, err := s.scopes.Grant(req.Scope); err != nil {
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
	// why: RFC 6749 section 6 — a refresh may ask for less scope than granted, never more; excess is dropped, not refused, and the grant keeps its scope
	issueFor := grant
	if req.Scope != "" {
		asked, _ := s.scopes.Grant(req.Scope)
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

// Revoke takes an access or a refresh token. A refresh token ends the whole grant, and an
// unknown token is not an error.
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

// Grants returns the apps a learner lets in at the moment.
func (s *Service) Grants(ctx context.Context, userID int64, now time.Time) ([]Grant, error) {
	all, err := s.grants.OAuthGrants(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list oauth grants: %w", err)
	}
	var live []Grant
	for _, g := range all {
		if !g.Expired(now) {
			live = append(live, g)
		}
	}
	return live, nil
}

// Disconnect ends the app's grants and tokens, and reports whether it had a grant.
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

// Forget drops the codes a learner has not used yet, for when they lose access.
func (s *Service) Forget(userID int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	maps.DeleteFunc(s.codes, func(_ string, c pendingCode) bool { return c.userID == userID })
}

// Purge deletes the codes and grants that expired by now.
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

func (s *Service) issueAccess(ctx context.Context, grant Grant, now time.Time) (string, error) {
	issued, err := s.tokens.Issue(ctx, accesstoken.IssueRequest{
		UserID: grant.UserID, Name: grant.ClientName, Scope: grant.Scope, ClientID: grant.ClientID, TTL: AccessTTL,
	}, now)
	if err != nil {
		return "", fmt.Errorf("issue access token: %w", err)
	}
	return issued.Secret, nil
}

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

func validChallenge(c string) bool {
	b, err := base64.RawURLEncoding.DecodeString(c)
	return err == nil && len(b) == sha256.Size
}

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
