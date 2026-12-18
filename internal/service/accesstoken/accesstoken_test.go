package accesstoken

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// fakeStore keeps tokens in memory, keyed by hash.
type fakeStore struct {
	byHash  map[string]domain.AccessToken
	touched map[string]time.Time
}

func newFakeStore() *fakeStore {
	return &fakeStore{byHash: map[string]domain.AccessToken{}, touched: map[string]time.Time{}}
}

func (f *fakeStore) PutAccessToken(_ context.Context, t domain.AccessToken, hash string) error {
	f.byHash[hash] = t
	return nil
}

func (f *fakeStore) AccessTokenByHash(_ context.Context, hash string) (domain.AccessToken, bool, error) {
	t, ok := f.byHash[hash]
	return t, ok, nil
}

func (f *fakeStore) AccessTokens(_ context.Context, userID int64) ([]domain.AccessToken, error) {
	var out []domain.AccessToken
	for _, t := range f.byHash {
		if t.UserID == userID {
			out = append(out, t)
		}
	}
	return out, nil
}

func (f *fakeStore) DeleteAccessToken(_ context.Context, userID int64, id string) (bool, error) {
	for hash, t := range f.byHash {
		if t.UserID == userID && t.ID == id {
			delete(f.byHash, hash)
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) DeleteAccessTokenByHash(_ context.Context, hash string) (domain.AccessToken, bool, error) {
	t, ok := f.byHash[hash]
	delete(f.byHash, hash)
	return t, ok, nil
}

func (f *fakeStore) DeleteClientAccessTokens(_ context.Context, userID int64, clientID string) error {
	for hash, t := range f.byHash {
		if t.UserID == userID && t.ClientID == clientID {
			delete(f.byHash, hash)
		}
	}
	return nil
}

func (f *fakeStore) TouchAccessToken(_ context.Context, id string, at time.Time) error {
	f.touched[id] = at
	return nil
}

func (f *fakeStore) PurgeAccessTokens(_ context.Context, now time.Time) error {
	for hash, t := range f.byHash {
		if t.Expired(now) {
			delete(f.byHash, hash)
		}
	}
	return nil
}

var testNow = time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)

func newTestService(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	s, err := New(store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return s, store
}

func TestIssueAndVerify(t *testing.T) {
	s, store := newTestService(t)
	issued, err := s.Issue(context.Background(), IssueRequest{UserID: 7, Name: " laptop ", Scope: domain.ScopeProgressRead, TTL: time.Hour}, testNow)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if !strings.HasPrefix(issued.Secret, Prefix) || issued.Token.Name != "laptop" {
		t.Errorf("Issue = %q, %+v; want a prefixed secret and a trimmed name", issued.Secret, issued.Token)
	}
	if _, stored := store.byHash[issued.Secret]; stored {
		t.Error("the secret itself was stored; want only its hash")
	}
	got, err := s.Verify(context.Background(), issued.Secret, testNow.Add(time.Minute))
	if err != nil || got.ID != issued.Token.ID || got.UserID != 7 {
		t.Fatalf("Verify = %+v, %v; want the issued token", got, err)
	}
	if store.touched[got.ID].IsZero() {
		t.Error("Verify did not record the token's use")
	}
	if _, err := s.Verify(context.Background(), issued.Secret, testNow.Add(time.Hour)); !errors.Is(err, ErrInvalid) {
		t.Errorf("Verify after expiry = %v, want ErrInvalid", err)
	}
}

func TestVerifyRejects(t *testing.T) {
	s, _ := newTestService(t)
	for _, secret := range []string{"", "ngf_unknown", "not-a-token"} {
		if _, err := s.Verify(context.Background(), secret, testNow); !errors.Is(err, ErrInvalid) {
			t.Errorf("Verify(%q) = %v, want ErrInvalid", secret, err)
		}
	}
}

func TestIssueRejects(t *testing.T) {
	tests := []struct {
		name string
		req  IssueRequest
		want error
	}{
		{name: "guest", req: IssueRequest{UserID: -5, Name: "x"}, want: ErrGuest},
		{name: "empty name", req: IssueRequest{UserID: 7, Name: "  "}, want: ErrBadName},
		{name: "long name", req: IssueRequest{UserID: 7, Name: strings.Repeat("字", MaxNameLength+1)}, want: ErrBadName},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestService(t)
			if _, err := s.Issue(context.Background(), tt.req, testNow); !errors.Is(err, tt.want) {
				t.Errorf("Issue = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestIssueCapsPersonalTokens(t *testing.T) {
	s, _ := newTestService(t)
	for range MaxPersonal {
		if _, err := s.Issue(context.Background(), IssueRequest{UserID: 7, Name: "t"}, testNow); err != nil {
			t.Fatalf("Issue: %v", err)
		}
	}
	if _, err := s.Issue(context.Background(), IssueRequest{UserID: 7, Name: "t"}, testNow); !errors.Is(err, ErrTooMany) {
		t.Errorf("Issue past the cap = %v, want ErrTooMany", err)
	}
	if _, err := s.Issue(context.Background(), IssueRequest{UserID: 7, Name: "app", ClientID: "https://client.example"}, testNow); err != nil {
		t.Errorf("Issue for a client = %v; the cap is for personal tokens only", err)
	}
}

func TestRevoke(t *testing.T) {
	s, _ := newTestService(t)
	issued, err := s.Issue(context.Background(), IssueRequest{UserID: 7, Name: "t"}, testNow)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if err := s.Revoke(context.Background(), 8, issued.Token.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Revoke by another learner = %v, want ErrNotFound", err)
	}
	if err := s.Revoke(context.Background(), 7, issued.Token.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, err := s.Verify(context.Background(), issued.Secret, testNow); !errors.Is(err, ErrInvalid) {
		t.Errorf("Verify after revoke = %v, want ErrInvalid", err)
	}
}

func TestRevokeSecretAndClient(t *testing.T) {
	ctx := context.Background()
	s, _ := newTestService(t)
	const client = "https://client.example/meta.json"
	issue := func(clientID string) Issued {
		t.Helper()
		issued, err := s.Issue(ctx, IssueRequest{UserID: 7, Name: "t", ClientID: clientID}, testNow)
		if err != nil {
			t.Fatalf("Issue: %v", err)
		}
		return issued
	}
	personal, app, app2 := issue(""), issue(client), issue(client)

	got, ok, err := s.RevokeSecret(ctx, app.Secret)
	if err != nil || !ok || got.ID != app.Token.ID {
		t.Errorf("RevokeSecret = %+v, %v, %v; want token %s", got, ok, err, app.Token.ID)
	}
	if _, ok, err := s.RevokeSecret(ctx, "not-a-token"); err != nil || ok {
		t.Errorf("RevokeSecret(garbage) = %v, %v; want not found", ok, err)
	}

	if err := s.RevokeClient(ctx, 7, client); err != nil {
		t.Fatalf("RevokeClient: %v", err)
	}
	if _, err := s.Verify(ctx, app2.Secret, testNow); !errors.Is(err, ErrInvalid) {
		t.Errorf("Verify after RevokeClient = %v, want ErrInvalid", err)
	}
	if _, err := s.Verify(ctx, personal.Secret, testNow); err != nil {
		t.Errorf("Verify(personal) after RevokeClient = %v, want it to survive", err)
	}
}

func TestHasScope(t *testing.T) {
	if !HasScope("a progress:read b", domain.ScopeProgressRead) || HasScope("progress:readx", domain.ScopeProgressRead) {
		t.Error("HasScope must match whole space-separated scopes")
	}
}
