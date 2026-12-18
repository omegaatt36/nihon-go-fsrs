// Package accesstoken issues and checks the tokens an AI assistant reads a
// learner's progress with. A token's secret is shown once; only its hash is
// stored.
package accesstoken

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// Prefix starts every secret, so a token pasted somewhere it should not be is
// easy to recognize and to scan for.
const Prefix = "ngf_"

// MaxPersonal is how many personal tokens one learner may hold.
const MaxPersonal = 10

// MaxNameLength bounds a token's name, in characters.
const MaxNameLength = 64

var (
	// ErrInvalid means the secret matches no live token.
	ErrInvalid = errors.New("invalid access token")
	// ErrNotFound means the learner has no token with that ID.
	ErrNotFound = errors.New("access token not found")
	// ErrTooMany means the learner already holds MaxPersonal personal tokens.
	ErrTooMany = errors.New("too many access tokens")
	// ErrBadName means the name is empty or longer than MaxNameLength.
	ErrBadName = errors.New("access token name must be 1 to 64 characters")
	// ErrGuest means a guest account asked for a token; guests are
	// short-lived and shared, so they never get one.
	ErrGuest = errors.New("guests cannot hold access tokens")
)

// Store persists tokens by the hash of their secret.
type Store interface {
	PutAccessToken(ctx context.Context, t domain.AccessToken, tokenHash string) error
	AccessTokenByHash(ctx context.Context, tokenHash string) (domain.AccessToken, bool, error)
	AccessTokens(ctx context.Context, userID int64) ([]domain.AccessToken, error)
	DeleteAccessToken(ctx context.Context, userID int64, id string) (bool, error)
	DeleteAccessTokenByHash(ctx context.Context, tokenHash string) (domain.AccessToken, bool, error)
	DeleteClientAccessTokens(ctx context.Context, userID int64, clientID string) error
	TouchAccessToken(ctx context.Context, id string, at time.Time) error
	PurgeAccessTokens(ctx context.Context, now time.Time) error
}

// Service issues, checks and revokes access tokens.
type Service struct {
	store Store
}

// New builds a Service over store.
func New(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("access tokens need a store")
	}
	return &Service{store: store}, nil
}

// Issued is a token and its secret, which is never readable again.
type Issued struct {
	Secret string
	Token  domain.AccessToken
}

// IssueRequest describes a token to issue.
type IssueRequest struct {
	UserID int64
	Name   string
	Scope  string
	// ClientID is empty for a personal token.
	ClientID string
	// TTL is how long the token lives; zero never expires.
	TTL time.Duration
}

// Issue creates a token. Personal tokens are capped at MaxPersonal per learner.
func (s *Service) Issue(ctx context.Context, req IssueRequest, now time.Time) (Issued, error) {
	if req.UserID < 0 {
		return Issued{}, ErrGuest
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > MaxNameLength {
		return Issued{}, ErrBadName
	}
	if req.ClientID == "" {
		held, err := s.Personal(ctx, req.UserID, now)
		if err != nil {
			return Issued{}, err
		}
		if len(held) >= MaxPersonal {
			return Issued{}, ErrTooMany
		}
	}
	secret, err := randomString(32)
	if err != nil {
		return Issued{}, err
	}
	id, err := randomHex(8)
	if err != nil {
		return Issued{}, err
	}
	t := domain.AccessToken{
		ID: id, UserID: req.UserID, Name: name, Scope: req.Scope, ClientID: req.ClientID,
		CreatedAt: now.UTC().Truncate(time.Second),
	}
	if req.TTL > 0 {
		t.ExpiresAt = t.CreatedAt.Add(req.TTL)
	}
	secret = Prefix + secret
	if err := s.store.PutAccessToken(ctx, t, Hash(secret)); err != nil {
		return Issued{}, fmt.Errorf("store access token: %w", err)
	}
	return Issued{Secret: secret, Token: t}, nil
}

// Verify returns the live token secret belongs to, recording its use.
func (s *Service) Verify(ctx context.Context, secret string, now time.Time) (domain.AccessToken, error) {
	if !strings.HasPrefix(secret, Prefix) {
		return domain.AccessToken{}, ErrInvalid
	}
	t, ok, err := s.store.AccessTokenByHash(ctx, Hash(secret))
	if err != nil {
		return domain.AccessToken{}, fmt.Errorf("look up access token: %w", err)
	}
	if !ok || t.Expired(now) {
		return domain.AccessToken{}, ErrInvalid
	}
	// A missed last-used time is not worth refusing a valid token over.
	_ = s.store.TouchAccessToken(ctx, t.ID, now)
	return t, nil
}

// Personal lists the learner's live personal tokens, newest first.
func (s *Service) Personal(ctx context.Context, userID int64, now time.Time) ([]domain.AccessToken, error) {
	all, err := s.store.AccessTokens(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list access tokens: %w", err)
	}
	var personal []domain.AccessToken
	for _, t := range all {
		if t.ClientID == "" && !t.Expired(now) {
			personal = append(personal, t)
		}
	}
	return personal, nil
}

// Revoke deletes the learner's token id at once.
func (s *Service) Revoke(ctx context.Context, userID int64, id string) error {
	deleted, err := s.store.DeleteAccessToken(ctx, userID, id)
	if err != nil {
		return fmt.Errorf("revoke access token: %w", err)
	}
	if !deleted {
		return ErrNotFound
	}
	return nil
}

// RevokeSecret deletes the token secret belongs to and returns it; ok is
// false when there is no such token.
func (s *Service) RevokeSecret(ctx context.Context, secret string) (domain.AccessToken, bool, error) {
	if !strings.HasPrefix(secret, Prefix) {
		return domain.AccessToken{}, false, nil
	}
	t, ok, err := s.store.DeleteAccessTokenByHash(ctx, Hash(secret))
	if err != nil {
		return domain.AccessToken{}, false, fmt.Errorf("revoke access token: %w", err)
	}
	return t, ok, nil
}

// RevokeClient deletes every token the learner gave the OAuth client
// clientID.
func (s *Service) RevokeClient(ctx context.Context, userID int64, clientID string) error {
	if err := s.store.DeleteClientAccessTokens(ctx, userID, clientID); err != nil {
		return fmt.Errorf("revoke client access tokens: %w", err)
	}
	return nil
}

// Purge deletes every token that expired at or before now.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	if err := s.store.PurgeAccessTokens(ctx, now); err != nil {
		return fmt.Errorf("purge access tokens: %w", err)
	}
	return nil
}

// Hash is the stored form of a secret.
func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// HasScope reports whether a space-separated scope list grants want.
func HasScope(scope, want string) bool {
	for _, s := range strings.Fields(scope) {
		if s == want {
			return true
		}
	}
	return false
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
