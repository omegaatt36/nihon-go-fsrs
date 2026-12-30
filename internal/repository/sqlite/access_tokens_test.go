package sqlite

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

func TestAccessTokenLifecycle(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC)
	forever := accesstoken.Token{ID: "a1", UserID: 42, Name: "laptop", Scope: domain.ScopeProgressRead, CreatedAt: now}
	hour := accesstoken.Token{ID: "b2", UserID: 42, Name: "app", Scope: domain.ScopeProgressRead, ClientID: "https://client.example", CreatedAt: now.Add(time.Second), ExpiresAt: now.Add(time.Hour)}
	if err := s.PutAccessToken(ctx, forever, "hash-a"); err != nil {
		t.Fatalf("PutAccessToken: %v", err)
	}
	if err := s.PutAccessToken(ctx, hour, "hash-b"); err != nil {
		t.Fatalf("PutAccessToken: %v", err)
	}

	got, ok, err := s.AccessTokenByHash(ctx, "hash-b")
	if err != nil || !ok || !reflect.DeepEqual(got, hour) {
		t.Fatalf("AccessTokenByHash = %+v, %v, %v; want %+v", got, ok, err, hour)
	}
	if _, ok, err := s.AccessTokenByHash(ctx, "missing"); err != nil || ok {
		t.Errorf("AccessTokenByHash(missing) = %v, %v; want not found", ok, err)
	}

	if err := s.TouchAccessToken(ctx, "a1", now.Add(time.Minute)); err != nil {
		t.Fatalf("TouchAccessToken: %v", err)
	}
	if err := s.TouchAccessToken(ctx, "a1", now.Add(time.Minute+time.Second)); err != nil {
		t.Fatalf("TouchAccessToken: %v", err)
	}
	list, err := s.AccessTokens(ctx, 42)
	if err != nil || len(list) != 2 || list[0].ID != "b2" {
		t.Fatalf("AccessTokens = %+v, %v; want both, newest first", list, err)
	}
	if want := now.Add(time.Minute); !list[1].LastUsedAt.Equal(want) {
		t.Errorf("LastUsedAt = %v, want %v: a use within a minute is not written", list[1].LastUsedAt, want)
	}

	if err := s.PurgeAccessTokens(ctx, now.Add(time.Hour)); err != nil {
		t.Fatalf("PurgeAccessTokens: %v", err)
	}
	if _, ok, _ := s.AccessTokenByHash(ctx, "hash-b"); ok {
		t.Error("expired token survived the purge")
	}
	if deleted, err := s.DeleteAccessToken(ctx, 7, "a1"); err != nil || deleted {
		t.Errorf("DeleteAccessToken by another user = %v, %v; want nothing deleted", deleted, err)
	}
	if deleted, err := s.DeleteAccessToken(ctx, 42, "a1"); err != nil || !deleted {
		t.Errorf("DeleteAccessToken = %v, %v; want deleted", deleted, err)
	}
}
