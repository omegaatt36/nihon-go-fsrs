package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const accessTokenColumns = `id, user_id, name, scope, client_id, created_at, expires_at, last_used_at`

// PutAccessToken stores a token under the hash of its secret.
func (s *Store) PutAccessToken(ctx context.Context, t domain.AccessToken, tokenHash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO access_tokens(id, token_hash, user_id, name, scope, client_id, created_at, expires_at, last_used_at) VALUES(?,?,?,?,?,?,?,?,?)`,
		t.ID, tokenHash, t.UserID, t.Name, t.Scope, t.ClientID, formatTime(t.CreatedAt), nullTime(t.ExpiresAt), nullTime(t.LastUsedAt))
	if err != nil {
		return fmt.Errorf("sqlite: put access token: %w", err)
	}
	return nil
}

// AccessTokenByHash finds the token whose secret hashes to tokenHash; ok is
// false when there is none. Expiry is the caller's to check.
func (s *Store) AccessTokenByHash(ctx context.Context, tokenHash string) (domain.AccessToken, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+accessTokenColumns+` FROM access_tokens WHERE token_hash=?`, tokenHash)
	t, err := scanAccessToken(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AccessToken{}, false, nil
	}
	if err != nil {
		return domain.AccessToken{}, false, fmt.Errorf("sqlite: access token by hash: %w", err)
	}
	return t, true, nil
}

// AccessTokens lists userID's tokens, newest first.
func (s *Store) AccessTokens(ctx context.Context, userID int64) ([]domain.AccessToken, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+accessTokenColumns+` FROM access_tokens WHERE user_id=? ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list access tokens: %w", err)
	}
	defer rows.Close()
	var tokens []domain.AccessToken
	for rows.Next() {
		t, err := scanAccessToken(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scan access token: %w", err)
		}
		tokens = append(tokens, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list access tokens: %w", err)
	}
	return tokens, nil
}

// DeleteAccessToken deletes userID's token id; deleted is false when they
// have no such token.
func (s *Store) DeleteAccessToken(ctx context.Context, userID int64, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM access_tokens WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete access token: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: delete access token: %w", err)
	}
	return n > 0, nil
}

// DeleteAccessTokenByHash deletes the token whose secret hashes to
// tokenHash, returning it; ok is false when there is none.
func (s *Store) DeleteAccessTokenByHash(ctx context.Context, tokenHash string) (domain.AccessToken, bool, error) {
	row := s.db.QueryRowContext(ctx, `DELETE FROM access_tokens WHERE token_hash=? RETURNING `+accessTokenColumns, tokenHash)
	t, err := scanAccessToken(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AccessToken{}, false, nil
	}
	if err != nil {
		return domain.AccessToken{}, false, fmt.Errorf("sqlite: delete access token by hash: %w", err)
	}
	return t, true, nil
}

// DeleteClientAccessTokens deletes every token userID gave the OAuth client
// clientID.
func (s *Store) DeleteClientAccessTokens(ctx context.Context, userID int64, clientID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM access_tokens WHERE user_id=? AND client_id=?`, userID, clientID); err != nil {
		return fmt.Errorf("sqlite: delete client access tokens: %w", err)
	}
	return nil
}

// TouchAccessToken records that token id was used at. Only a use a minute
// or more after the last one is written, so a busy assistant does not turn
// every read into a write.
func (s *Store) TouchAccessToken(ctx context.Context, id string, at time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE access_tokens SET last_used_at=? WHERE id=? AND (last_used_at IS NULL OR last_used_at<=?)`,
		formatTime(at), id, formatTime(at.Add(-time.Minute)))
	if err != nil {
		return fmt.Errorf("sqlite: touch access token: %w", err)
	}
	return nil
}

// PurgeAccessTokens deletes every token that expired at or before now.
func (s *Store) PurgeAccessTokens(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM access_tokens WHERE expires_at IS NOT NULL AND expires_at<=?`, formatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge access tokens: %w", err)
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccessToken(row rowScanner) (domain.AccessToken, error) {
	var (
		t                   domain.AccessToken
		created             string
		expires, lastUsedAt sql.NullString
	)
	if err := row.Scan(&t.ID, &t.UserID, &t.Name, &t.Scope, &t.ClientID, &created, &expires, &lastUsedAt); err != nil {
		return domain.AccessToken{}, err
	}
	var err error
	if t.CreatedAt, err = parseTime(created); err != nil {
		return domain.AccessToken{}, fmt.Errorf("parse created_at: %w", err)
	}
	if t.ExpiresAt, err = parseNullTime(expires); err != nil {
		return domain.AccessToken{}, fmt.Errorf("parse expires_at: %w", err)
	}
	if t.LastUsedAt, err = parseNullTime(lastUsedAt); err != nil {
		return domain.AccessToken{}, fmt.Errorf("parse last_used_at: %w", err)
	}
	return t, nil
}

// nullTime stores the zero time as NULL.
func nullTime(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return sql.NullString{String: formatTime(t), Valid: true}
}

func parseNullTime(s sql.NullString) (time.Time, error) {
	if !s.Valid {
		return time.Time{}, nil
	}
	return parseTime(s.String)
}
