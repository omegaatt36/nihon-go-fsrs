package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestOAuthGrantLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	client := "https://client.example/meta.json"
	grant := oauth.Grant{
		ID: "g1", UserID: 42, ClientID: client, ClientName: "Example", Scope: domain.ScopeProgressRead,
		Resource: "https://app.example/mcp", CreatedAt: now, ExpiresAt: now.Add(time.Hour), LastUsedAt: now,
	}
	if err := s.PutOAuthGrant(ctx, grant, "r1"); err != nil {
		t.Fatalf("PutOAuthGrant: %v", err)
	}
	got, ok, err := s.OAuthGrantByRefresh(ctx, "r1")
	if err != nil || !ok || !reflect.DeepEqual(got, grant) {
		t.Fatalf("OAuthGrantByRefresh = %+v, %v, %v; want %+v", got, ok, err, grant)
	}

	later := now.Add(time.Minute)
	if rotated, err := s.RotateOAuthGrant(ctx, "g1", "r1", "r2", later.Add(time.Hour), later); err != nil || !rotated {
		t.Fatalf("RotateOAuthGrant = %v, %v; want rotated", rotated, err)
	}
	if rotated, err := s.RotateOAuthGrant(ctx, "g1", "r1", "r3", later, later); err != nil || rotated {
		t.Errorf("RotateOAuthGrant(stale) = %v, %v; want not rotated", rotated, err)
	}
	if _, ok, err := s.OAuthGrantByRefresh(ctx, "r1"); err != nil || ok {
		t.Errorf("OAuthGrantByRefresh(old) = %v, %v; want not found", ok, err)
	}
	got, ok, err = s.OAuthGrantByRefresh(ctx, "r2")
	if err != nil || !ok || !got.ExpiresAt.Equal(later.Add(time.Hour)) || !got.LastUsedAt.Equal(later) {
		t.Errorf("OAuthGrantByRefresh(new) = %+v, %v, %v; want extended grant", got, ok, err)
	}

	if err := s.PutOAuthGrant(ctx, oauth.Grant{ID: "g2", UserID: 42, ClientID: client, ClientName: "Example", Scope: "x", Resource: "r", CreatedAt: now, ExpiresAt: now, LastUsedAt: now}, "s1"); err != nil {
		t.Fatalf("PutOAuthGrant: %v", err)
	}
	if err := s.PurgeOAuthGrants(ctx, now); err != nil {
		t.Fatalf("PurgeOAuthGrants: %v", err)
	}
	grants, err := s.OAuthGrants(ctx, 42)
	if err != nil || len(grants) != 1 || grants[0].ID != "g1" {
		t.Errorf("OAuthGrants after purge = %+v, %v; want only g1", grants, err)
	}

	if deleted, err := s.DeleteClientOAuthGrants(ctx, 42, client); err != nil || !deleted {
		t.Errorf("DeleteClientOAuthGrants = %v, %v; want deleted", deleted, err)
	}
	if deleted, err := s.DeleteClientOAuthGrants(ctx, 42, client); err != nil || deleted {
		t.Errorf("DeleteClientOAuthGrants(again) = %v, %v; want nothing deleted", deleted, err)
	}
}

func TestDeleteAccessTokensForClient(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	personal := accesstoken.Token{ID: "p", UserID: 42, Name: "laptop", Scope: domain.ScopeProgressRead, CreatedAt: now}
	app := accesstoken.Token{ID: "c", UserID: 42, Name: "app", Scope: domain.ScopeProgressRead, ClientID: "https://client.example", CreatedAt: now}
	other := accesstoken.Token{ID: "o", UserID: 7, Name: "app", Scope: domain.ScopeProgressRead, ClientID: "https://client.example", CreatedAt: now}
	for hash, tok := range map[string]accesstoken.Token{"hp": personal, "hc": app, "ho": other} {
		if err := s.PutAccessToken(ctx, tok, hash); err != nil {
			t.Fatalf("PutAccessToken: %v", err)
		}
	}

	if err := s.DeleteClientAccessTokens(ctx, 42, "https://client.example"); err != nil {
		t.Fatalf("DeleteClientAccessTokens: %v", err)
	}
	left, err := s.AccessTokens(ctx, 42)
	if err != nil || len(left) != 1 || left[0].ID != "p" {
		t.Errorf("AccessTokens(42) = %+v, %v; want only the personal token", left, err)
	}

	got, ok, err := s.DeleteAccessTokenByHash(ctx, "ho")
	if err != nil || !ok || got.ID != "o" {
		t.Errorf("DeleteAccessTokenByHash = %+v, %v, %v; want token o", got, ok, err)
	}
	if _, ok, err := s.DeleteAccessTokenByHash(ctx, "ho"); err != nil || ok {
		t.Errorf("DeleteAccessTokenByHash(again) = %v, %v; want not found", ok, err)
	}
}
