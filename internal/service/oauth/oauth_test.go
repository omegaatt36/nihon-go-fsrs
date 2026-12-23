package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

// fakeGrants keeps grants in memory, keyed by refresh hash.
type fakeGrants struct {
	byHash map[string]domain.OAuthGrant
}

func (f *fakeGrants) PutOAuthGrant(_ context.Context, g domain.OAuthGrant, hash string) error {
	f.byHash[hash] = g
	return nil
}

func (f *fakeGrants) OAuthGrantByRefresh(_ context.Context, hash string) (domain.OAuthGrant, bool, error) {
	g, ok := f.byHash[hash]
	return g, ok, nil
}

func (f *fakeGrants) RotateOAuthGrant(_ context.Context, id, oldHash, newHash string, expiresAt, usedAt time.Time) (bool, error) {
	g, ok := f.byHash[oldHash]
	if !ok || g.ID != id {
		return false, nil
	}
	delete(f.byHash, oldHash)
	g.ExpiresAt, g.LastUsedAt = expiresAt, usedAt
	f.byHash[newHash] = g
	return true, nil
}

func (f *fakeGrants) OAuthGrants(_ context.Context, userID int64) ([]domain.OAuthGrant, error) {
	var out []domain.OAuthGrant
	for _, g := range f.byHash {
		if g.UserID == userID {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f *fakeGrants) DeleteOAuthGrant(_ context.Context, id string) error {
	for h, g := range f.byHash {
		if g.ID == id {
			delete(f.byHash, h)
		}
	}
	return nil
}

func (f *fakeGrants) DeleteClientOAuthGrants(_ context.Context, userID int64, clientID string) (bool, error) {
	deleted := false
	for h, g := range f.byHash {
		if g.UserID == userID && g.ClientID == clientID {
			delete(f.byHash, h)
			deleted = true
		}
	}
	return deleted, nil
}

func (f *fakeGrants) PurgeOAuthGrants(_ context.Context, now time.Time) error {
	for h, g := range f.byHash {
		if g.Expired(now) {
			delete(f.byHash, h)
		}
	}
	return nil
}

// fakeTokens hands out numbered access tokens and remembers live ones.
type fakeTokens struct {
	n    int
	live map[string]accesstoken.IssueRequest
}

func (f *fakeTokens) Issue(_ context.Context, req accesstoken.IssueRequest, _ time.Time) (accesstoken.Issued, error) {
	f.n++
	secret := accesstoken.Prefix + strings.Repeat("x", f.n)
	f.live[secret] = req
	return accesstoken.Issued{Secret: secret}, nil
}

func (f *fakeTokens) RevokeSecret(_ context.Context, secret string) (domain.AccessToken, bool, error) {
	_, ok := f.live[secret]
	delete(f.live, secret)
	return domain.AccessToken{}, ok, nil
}

func (f *fakeTokens) RevokeClient(_ context.Context, userID int64, clientID string) error {
	for s, req := range f.live {
		if req.UserID == userID && req.ClientID == clientID {
			delete(f.live, s)
		}
	}
	return nil
}

const (
	testClient   = "https://client.example/meta.json"
	testRedirect = "https://client.example/callback"
	testResource = "https://app.example/mcp"
	testVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

var testNow = time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)

func challengeFor(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func newTestService(t *testing.T) (*Service, *fakeGrants, *fakeTokens) {
	t.Helper()
	grants := &fakeGrants{byHash: map[string]domain.OAuthGrant{}}
	tokens := &fakeTokens{live: map[string]accesstoken.IssueRequest{}}
	s, err := New(grants, tokens, testResource)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, grants, tokens
}

func authorize(t *testing.T, s *Service) string {
	t.Helper()
	code, err := s.Authorize(AuthorizeRequest{
		UserID: 42, ClientID: testClient, ClientName: "Example", RedirectURI: testRedirect,
		CodeChallenge: challengeFor(testVerifier), Resource: testResource,
	}, testNow)
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	return code
}

func exchange(code string) ExchangeRequest {
	return ExchangeRequest{Code: code, CodeVerifier: testVerifier, ClientID: testClient, RedirectURI: testRedirect, Resource: testResource}
}

func TestCodeFlow(t *testing.T) {
	ctx := context.Background()
	s, grants, tokens := newTestService(t)
	code := authorize(t, s)

	set, err := s.Exchange(ctx, exchange(code), testNow.Add(time.Second))
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if set.Scope != domain.ScopeProgressRead || set.ExpiresIn != AccessTTL || !strings.HasPrefix(set.RefreshToken, RefreshPrefix) {
		t.Errorf("Exchange = %+v; want progress:read, one hour, a refresh token", set)
	}
	req, ok := tokens.live[set.AccessToken]
	if !ok || req.UserID != 42 || req.ClientID != testClient || req.Name != "Example" || req.TTL != AccessTTL {
		t.Errorf("issued access token = %+v, %v; want learner 42's one-hour token for the client", req, ok)
	}
	if len(grants.byHash) != 1 {
		t.Errorf("grants = %d, want 1", len(grants.byHash))
	}

	if _, err := s.Exchange(ctx, exchange(code), testNow.Add(time.Second)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("second Exchange = %v, want ErrInvalidGrant", err)
	}
}

func TestExchangeRejects(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(*ExchangeRequest)
		at   time.Duration
		want error
	}{
		"wrong verifier":   {edit: func(r *ExchangeRequest) { r.CodeVerifier = strings.Repeat("a", 43) }, want: ErrInvalidGrant},
		"short verifier":   {edit: func(r *ExchangeRequest) { r.CodeVerifier = "abc" }, want: ErrInvalidGrant},
		"other client":     {edit: func(r *ExchangeRequest) { r.ClientID = "https://evil.example/meta.json" }, want: ErrInvalidGrant},
		"other redirect":   {edit: func(r *ExchangeRequest) { r.RedirectURI = "https://client.example/other" }, want: ErrInvalidGrant},
		"other resource":   {edit: func(r *ExchangeRequest) { r.Resource = "https://evil.example/mcp" }, want: ErrInvalidTarget},
		"expired code":     {at: CodeTTL, want: ErrInvalidGrant},
		"missing verifier": {edit: func(r *ExchangeRequest) { r.CodeVerifier = "" }, want: ErrInvalidRequest},
		"unknown code":     {edit: func(r *ExchangeRequest) { r.Code = "nope" }, want: ErrInvalidGrant},
		"trailing slash":   {edit: func(r *ExchangeRequest) { r.Resource = testResource + "/" }},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := newTestService(t)
			req := exchange(authorize(t, s))
			if tc.edit != nil {
				tc.edit(&req)
			}
			_, err := s.Exchange(context.Background(), req, testNow.Add(tc.at))
			if !errors.Is(err, tc.want) && (tc.want != nil || err != nil) {
				t.Errorf("Exchange = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestForgetVoidsOnlyThatLearnersCodes(t *testing.T) {
	s, _, _ := newTestService(t)
	code := authorize(t, s)
	s.Forget(7)
	if len(s.codes) != 1 {
		t.Fatal("forgetting learner 7 took learner 42's code")
	}
	s.Forget(42)
	if _, err := s.Exchange(t.Context(), exchange(code), testNow.Add(time.Second)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("Exchange after Forget = %v, want ErrInvalidGrant", err)
	}
}

func TestAuthorizeRejects(t *testing.T) {
	good := AuthorizeRequest{UserID: 42, ClientID: testClient, RedirectURI: testRedirect, CodeChallenge: challengeFor(testVerifier)}
	for name, tc := range map[string]struct {
		edit func(*AuthorizeRequest)
		want error
	}{
		"guest":         {edit: func(r *AuthorizeRequest) { r.UserID = -3 }, want: ErrGuest},
		"bad challenge": {edit: func(r *AuthorizeRequest) { r.CodeChallenge = "plain-text" }, want: ErrInvalidRequest},
		"write scope":   {edit: func(r *AuthorizeRequest) { r.Scope = "progress:read progress:write" }, want: ErrInvalidScope},
		"other target":  {edit: func(r *AuthorizeRequest) { r.Resource = "https://evil.example/mcp" }, want: ErrInvalidTarget},
		"no redirect":   {edit: func(r *AuthorizeRequest) { r.RedirectURI = "" }, want: ErrInvalidRequest},
		"default scope": {},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, _ := newTestService(t)
			req := good
			if tc.edit != nil {
				tc.edit(&req)
			}
			if _, err := s.Authorize(req, testNow); !errors.Is(err, tc.want) && (tc.want != nil || err != nil) {
				t.Errorf("Authorize = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestRefreshRotates(t *testing.T) {
	ctx := context.Background()
	s, _, tokens := newTestService(t)
	first, err := s.Exchange(ctx, exchange(authorize(t, s)), testNow)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}

	later := testNow.Add(2 * time.Hour)
	second, err := s.Refresh(ctx, RefreshRequest{RefreshToken: first.RefreshToken, ClientID: testClient, Resource: testResource}, later)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if second.RefreshToken == first.RefreshToken || second.AccessToken == first.AccessToken {
		t.Errorf("Refresh returned the old tokens: %+v", second)
	}
	if _, ok := tokens.live[second.AccessToken]; !ok {
		t.Errorf("Refresh did not issue an access token")
	}

	if _, err := s.Refresh(ctx, RefreshRequest{RefreshToken: first.RefreshToken, ClientID: testClient}, later); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("Refresh with the old token = %v, want ErrInvalidGrant", err)
	}
	if _, err := s.Refresh(ctx, RefreshRequest{RefreshToken: second.RefreshToken, ClientID: "https://evil.example/meta.json"}, later); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("Refresh by another client = %v, want ErrInvalidGrant", err)
	}
	if _, err := s.Refresh(ctx, RefreshRequest{RefreshToken: second.RefreshToken, ClientID: testClient}, later.Add(RefreshTTL)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("Refresh after the grant lapsed = %v, want ErrInvalidGrant", err)
	}
}

func TestRevokeAndDisconnect(t *testing.T) {
	ctx := context.Background()
	s, grants, tokens := newTestService(t)
	set, err := s.Exchange(ctx, exchange(authorize(t, s)), testNow)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}

	if err := s.Revoke(ctx, set.AccessToken, testClient); err != nil {
		t.Fatalf("Revoke(access): %v", err)
	}
	if len(tokens.live) != 0 {
		t.Errorf("access token survived its revocation")
	}
	if err := s.Revoke(ctx, set.RefreshToken, "https://evil.example/meta.json"); err != nil || len(grants.byHash) != 1 {
		t.Errorf("Revoke by another client = %v with %d grants; want the grant kept", err, len(grants.byHash))
	}
	if err := s.Revoke(ctx, set.RefreshToken, testClient); err != nil || len(grants.byHash) != 0 {
		t.Errorf("Revoke(refresh) = %v with %d grants; want the grant gone", err, len(grants.byHash))
	}
	if err := s.Revoke(ctx, "unknown", testClient); err != nil {
		t.Errorf("Revoke(unknown) = %v, want nil", err)
	}

	again, err := s.Exchange(ctx, exchange(authorize(t, s)), testNow)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	listed, err := s.Grants(ctx, 42, testNow)
	if err != nil || len(listed) != 1 || listed[0].ClientName != "Example" {
		t.Errorf("Grants = %+v, %v; want the one grant", listed, err)
	}
	if deleted, err := s.Disconnect(ctx, 42, testClient); err != nil || !deleted {
		t.Errorf("Disconnect = %v, %v; want deleted", deleted, err)
	}
	if _, ok := tokens.live[again.AccessToken]; ok {
		t.Errorf("Disconnect left the client's access token live")
	}
}

func TestDisplayName(t *testing.T) {
	for _, tc := range []struct{ name, client, want string }{
		{name: " Claude ", client: testClient, want: "Claude"},
		{name: "", client: testClient, want: "client.example"},
		{name: strings.Repeat("長", 70), client: testClient, want: strings.Repeat("長", 64)},
		{name: "", client: "::", want: "AI app"},
	} {
		if got := displayName(tc.name, tc.client); got != tc.want {
			t.Errorf("displayName(%q, %q) = %q, want %q", tc.name, tc.client, got, tc.want)
		}
	}
}

func TestCheckScope(t *testing.T) {
	tests := []struct {
		name    string
		scope   string
		want    string
		wantErr error
	}{
		{name: "nothing asked", scope: "", want: "progress:read"},
		{name: "read", scope: "progress:read", want: "progress:read"},
		{name: "suggest alone still reads", scope: "cards:suggest", want: "progress:read cards:suggest"},
		{name: "both in any order", scope: "cards:suggest  progress:read", want: "progress:read cards:suggest"},
		{name: "repeated", scope: "cards:suggest cards:suggest", want: "progress:read cards:suggest"},
		{name: "unknown", scope: "progress:read progress:write", wantErr: ErrInvalidScope},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckScope(tt.scope)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("CheckScope(%q) = %q, %v; want %q, %v", tt.scope, got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestNarrowScope(t *testing.T) {
	if got := NarrowScope("progress:read cards:suggest", false); got != "progress:read" {
		t.Errorf("NarrowScope without suggestions = %q, want progress:read", got)
	}
	if got := NarrowScope("progress:read cards:suggest", true); got != "progress:read cards:suggest" {
		t.Errorf("NarrowScope with suggestions = %q, want both", got)
	}
}

func TestRefreshKeepsTheGrantedScope(t *testing.T) {
	ctx := context.Background()
	s, _, tokens := newTestService(t)
	readOnly, err := s.Exchange(ctx, exchange(authorize(t, s)), testNow)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	more, err := s.Refresh(ctx, RefreshRequest{RefreshToken: readOnly.RefreshToken, ClientID: testClient, Scope: "progress:read cards:suggest"}, testNow)
	if err != nil || more.Scope != "progress:read" || tokens.live[more.AccessToken].Scope != "progress:read" {
		t.Errorf("Refresh asking for more = %q, %v; want only the allowed progress:read", more.Scope, err)
	}
	if _, err := s.Refresh(ctx, RefreshRequest{RefreshToken: more.RefreshToken, ClientID: testClient, Scope: "progress:write"}, testNow); !errors.Is(err, ErrInvalidScope) {
		t.Errorf("Refresh asking for an unknown scope = %v, want ErrInvalidScope", err)
	}

	code, err := s.Authorize(AuthorizeRequest{
		UserID: 42, ClientID: testClient, ClientName: "Example", RedirectURI: testRedirect,
		CodeChallenge: challengeFor(testVerifier), Scope: "cards:suggest", Resource: testResource,
	}, testNow)
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	both, err := s.Exchange(ctx, exchange(code), testNow)
	if err != nil {
		t.Fatalf("Exchange: %v", err)
	}
	if both.Scope != "progress:read cards:suggest" || tokens.live[both.AccessToken].Scope != both.Scope {
		t.Errorf("Exchange scope = %q, token scope %q; want progress:read cards:suggest", both.Scope, tokens.live[both.AccessToken].Scope)
	}
	again, err := s.Refresh(ctx, RefreshRequest{RefreshToken: both.RefreshToken, ClientID: testClient, Scope: "progress:read"}, testNow)
	if err != nil {
		t.Fatalf("Refresh asking for less: %v", err)
	}
	if again.Scope != "progress:read" || tokens.live[again.AccessToken].Scope != "progress:read" {
		t.Errorf("Refresh asking for less = %q, want progress:read", again.Scope)
	}
	last, err := s.Refresh(ctx, RefreshRequest{RefreshToken: again.RefreshToken, ClientID: testClient}, testNow)
	if err != nil || last.Scope != both.Scope {
		t.Errorf("Refresh asking for nothing = %q, %v; want the grant's %q", last.Scope, err, both.Scope)
	}
}
