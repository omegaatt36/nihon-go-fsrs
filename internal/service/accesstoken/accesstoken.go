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

const Prefix = "ngf_"

const MaxPersonal = 10

const MaxNameLength = 64

var (
	ErrInvalid  = errors.New("invalid access token")
	ErrNotFound = errors.New("access token not found")
	ErrTooMany  = errors.New("too many access tokens")
	ErrBadName  = errors.New("access token name must be 1 to 64 characters")
	ErrGuest    = errors.New("guests cannot hold access tokens")
)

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

type Service struct {
	store Store
}

func New(store Store) (*Service, error) {
	if store == nil {
		return nil, errors.New("access tokens need a store")
	}
	return &Service{store: store}, nil
}

type Issued struct {
	Secret string
	Token  domain.AccessToken
}

type IssueRequest struct {
	UserID   int64
	Name     string
	Scope    string
	ClientID string
	TTL      time.Duration
}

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
	_ = s.store.TouchAccessToken(ctx, t.ID, now)
	return t, nil
}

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

func (s *Service) RevokeClient(ctx context.Context, userID int64, clientID string) error {
	if err := s.store.DeleteClientAccessTokens(ctx, userID, clientID); err != nil {
		return fmt.Errorf("revoke client access tokens: %w", err)
	}
	return nil
}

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
