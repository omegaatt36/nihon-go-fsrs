package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const oauthGrantColumns = `id, user_id, client_id, client_name, scope, resource, created_at, expires_at, last_used_at`

// PutOAuthGrant stores a grant under the hash of its refresh token.
func (s *Store) PutOAuthGrant(ctx context.Context, g domain.OAuthGrant, refreshHash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO oauth_grants(id, refresh_hash, user_id, client_id, client_name, scope, resource, created_at, expires_at, last_used_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		g.ID, refreshHash, g.UserID, g.ClientID, g.ClientName, g.Scope, g.Resource, formatTime(g.CreatedAt), formatTime(g.ExpiresAt), formatTime(g.LastUsedAt))
	if err != nil {
		return fmt.Errorf("sqlite: put oauth grant: %w", err)
	}
	return nil
}

// OAuthGrantByRefresh finds the grant whose current refresh token hashes to
// refreshHash; ok is false when there is none. Expiry is the caller's to
// check.
func (s *Store) OAuthGrantByRefresh(ctx context.Context, refreshHash string) (domain.OAuthGrant, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+oauthGrantColumns+` FROM oauth_grants WHERE refresh_hash=?`, refreshHash)
	g, err := scanOAuthGrant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.OAuthGrant{}, false, nil
	}
	if err != nil {
		return domain.OAuthGrant{}, false, fmt.Errorf("sqlite: oauth grant by refresh: %w", err)
	}
	return g, true, nil
}

// RotateOAuthGrant swaps grant id's refresh token from oldHash to newHash and
// extends it to expiresAt. rotated is false when oldHash is no longer the
// grant's current token, as when two refreshes race.
func (s *Store) RotateOAuthGrant(ctx context.Context, id, oldHash, newHash string, expiresAt, usedAt time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE oauth_grants SET refresh_hash=?, expires_at=?, last_used_at=? WHERE id=? AND refresh_hash=?`,
		newHash, formatTime(expiresAt), formatTime(usedAt), id, oldHash)
	if err != nil {
		return false, fmt.Errorf("sqlite: rotate oauth grant: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: rotate oauth grant: %w", err)
	}
	return n > 0, nil
}

// OAuthGrants lists userID's grants, newest first.
func (s *Store) OAuthGrants(ctx context.Context, userID int64) ([]domain.OAuthGrant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+oauthGrantColumns+` FROM oauth_grants WHERE user_id=? ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list oauth grants: %w", err)
	}
	defer rows.Close()
	var grants []domain.OAuthGrant
	for rows.Next() {
		g, err := scanOAuthGrant(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scan oauth grant: %w", err)
		}
		grants = append(grants, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list oauth grants: %w", err)
	}
	return grants, nil
}

// DeleteOAuthGrant deletes grant id.
func (s *Store) DeleteOAuthGrant(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE id=?`, id); err != nil {
		return fmt.Errorf("sqlite: delete oauth grant: %w", err)
	}
	return nil
}

// DeleteClientOAuthGrants deletes every grant userID gave clientID; deleted
// is false when there was none.
func (s *Store) DeleteClientOAuthGrants(ctx context.Context, userID int64, clientID string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE user_id=? AND client_id=?`, userID, clientID)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete client oauth grants: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: delete client oauth grants: %w", err)
	}
	return n > 0, nil
}

// PurgeOAuthGrants deletes every grant that expired at or before now.
func (s *Store) PurgeOAuthGrants(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE expires_at<=?`, formatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge oauth grants: %w", err)
	}
	return nil
}

func scanOAuthGrant(row rowScanner) (domain.OAuthGrant, error) {
	var (
		g                         domain.OAuthGrant
		created, expires, lastUse string
	)
	if err := row.Scan(&g.ID, &g.UserID, &g.ClientID, &g.ClientName, &g.Scope, &g.Resource, &created, &expires, &lastUse); err != nil {
		return domain.OAuthGrant{}, err
	}
	var err error
	if g.CreatedAt, err = parseTime(created); err != nil {
		return domain.OAuthGrant{}, fmt.Errorf("parse created_at: %w", err)
	}
	if g.ExpiresAt, err = parseTime(expires); err != nil {
		return domain.OAuthGrant{}, fmt.Errorf("parse expires_at: %w", err)
	}
	if g.LastUsedAt, err = parseTime(lastUse); err != nil {
		return domain.OAuthGrant{}, fmt.Errorf("parse last_used_at: %w", err)
	}
	return g, nil
}
