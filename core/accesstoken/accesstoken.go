// Package accesstoken issues the bearer tokens apps read a learner's data with. A store
// keeps only the hash of each secret, so a copied database lets nobody in.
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
)

// Prefix starts every secret, so a leaked one is easy to recognize.
const Prefix = "ngf_"

// MaxPersonal is how many live personal tokens a learner may hold.
const MaxPersonal = 10

const MaxNameLength = 64

var (
	ErrInvalid  = errors.New("invalid access token")
	ErrNotFound = errors.New("access token not found")
	ErrTooMany  = errors.New("too many access tokens")
	ErrBadName  = errors.New("access token name must be 1 to 64 characters")
	ErrGuest    = errors.New("guests cannot hold access tokens")
)

// Token is an access token without its secret.
type Token struct {
	ID     string
	UserID int64
	Name   string
	// Scope lists what the token allows, separated by spaces.
	Scope string
	// ClientID names the app that holds the token, and is empty for a personal one.
	ClientID  string
	CreatedAt time.Time
	// ExpiresAt is zero for a token that lasts until it is revoked.
	ExpiresAt  time.Time
	LastUsedAt time.Time
}

func (t Token) Expired(now time.Time) bool {
	return !t.ExpiresAt.IsZero() && !now.Before(t.ExpiresAt)
}

// Store keeps tokens by the Hash of their secret.
type Store interface {
	PutAccessToken(ctx context.Context, t Token, tokenHash string) error
	AccessTokenByHash(ctx context.Context, tokenHash string) (Token, bool, error)
	AccessTokens(ctx context.Context, userID int64) ([]Token, error)
	DeleteAccessToken(ctx context.Context, userID int64, id string) (bool, error)
	DeleteAccessTokenByHash(ctx context.Context, tokenHash string) (Token, bool, error)
	DeleteClientAccessTokens(ctx context.Context, userID int64, clientID string) error
	TouchAccessToken(ctx context.Context, id string, at time.Time) error
	PurgeAccessTokens(ctx context.Context, now time.Time) error
}

// Service issues, checks and revokes tokens.
type Service struct {
	store Store
}

func New(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("access tokens need a store")
	}
	return &Service{store: store}, nil
}

// Issued is a new token with its secret, which cannot be read again.
type Issued struct {
	Secret string
	Token  Token
}

type IssueRequest struct {
	UserID   int64
	Name     string
	Scope    string
	ClientID string
	// TTL is zero for a token that does not expire.
	TTL time.Duration
}

// Issue refuses guests, whose user IDs are negative.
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
	t := Token{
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

// Verify returns ErrInvalid for a secret that is unknown, revoked or expired.
func (s *Service) Verify(ctx context.Context, secret string, now time.Time) (Token, error) {
	if !strings.HasPrefix(secret, Prefix) {
		return Token{}, ErrInvalid
	}
	t, ok, err := s.store.AccessTokenByHash(ctx, Hash(secret))
	if err != nil {
		return Token{}, fmt.Errorf("look up access token: %w", err)
	}
	if !ok || t.Expired(now) {
		return Token{}, ErrInvalid
	}
	_ = s.store.TouchAccessToken(ctx, t.ID, now)
	return t, nil
}

// Personal returns the live tokens a learner made by hand.
func (s *Service) Personal(ctx context.Context, userID int64, now time.Time) ([]Token, error) {
	all, err := s.store.AccessTokens(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list access tokens: %w", err)
	}
	var personal []Token
	for _, t := range all {
		if t.ClientID == "" && !t.Expired(now) {
			personal = append(personal, t)
		}
	}
	return personal, nil
}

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

// RevokeSecret reports false for a secret that is not a live token.
func (s *Service) RevokeSecret(ctx context.Context, secret string) (Token, bool, error) {
	if !strings.HasPrefix(secret, Prefix) {
		return Token{}, false, nil
	}
	t, ok, err := s.store.DeleteAccessTokenByHash(ctx, Hash(secret))
	if err != nil {
		return Token{}, false, fmt.Errorf("revoke access token: %w", err)
	}
	return t, ok, nil
}

// RevokeClient revokes every token the app holds for the learner.
func (s *Service) RevokeClient(ctx context.Context, userID int64, clientID string) error {
	if err := s.store.DeleteClientAccessTokens(ctx, userID, clientID); err != nil {
		return fmt.Errorf("revoke client access tokens: %w", err)
	}
	return nil
}

// Purge deletes the tokens that expired by now.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	if err := s.store.PurgeAccessTokens(ctx, now); err != nil {
		return fmt.Errorf("purge access tokens: %w", err)
	}
	return nil
}

func Hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// HasScope reports whether scope, a list separated by spaces, holds want.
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
