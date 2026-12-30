package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/oauth"
)

const oauthGrantColumns = `id, user_id, client_id, client_name, scope, resource, created_at, expires_at, last_used_at`

func (s *Store) PutOAuthGrant(ctx context.Context, g oauth.Grant, refreshHash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO oauth_grants(id, refresh_hash, user_id, client_id, client_name, scope, resource, created_at, expires_at, last_used_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		g.ID, refreshHash, g.UserID, g.ClientID, g.ClientName, g.Scope, g.Resource, FormatTime(g.CreatedAt), FormatTime(g.ExpiresAt), FormatTime(g.LastUsedAt))
	if err != nil {
		return fmt.Errorf("sqlite: put oauth grant: %w", err)
	}
	return nil
}

func (s *Store) OAuthGrantByRefresh(ctx context.Context, refreshHash string) (oauth.Grant, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+oauthGrantColumns+` FROM oauth_grants WHERE refresh_hash=?`, refreshHash)
	g, err := scanOAuthGrant(row)
	if errors.Is(err, sql.ErrNoRows) {
		return oauth.Grant{}, false, nil
	}
	if err != nil {
		return oauth.Grant{}, false, fmt.Errorf("sqlite: oauth grant by refresh: %w", err)
	}
	return g, true, nil
}

func (s *Store) RotateOAuthGrant(ctx context.Context, id, oldHash, newHash string, expiresAt, usedAt time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx,
		`UPDATE oauth_grants SET refresh_hash=?, expires_at=?, last_used_at=? WHERE id=? AND refresh_hash=?`,
		newHash, FormatTime(expiresAt), FormatTime(usedAt), id, oldHash)
	if err != nil {
		return false, fmt.Errorf("sqlite: rotate oauth grant: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: rotate oauth grant: %w", err)
	}
	return n > 0, nil
}

func (s *Store) OAuthGrants(ctx context.Context, userID int64) ([]oauth.Grant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+oauthGrantColumns+` FROM oauth_grants WHERE user_id=? ORDER BY created_at DESC, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list oauth grants: %w", err)
	}
	defer rows.Close()
	var grants []oauth.Grant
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

func (s *Store) DeleteOAuthGrant(ctx context.Context, id string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE id=?`, id); err != nil {
		return fmt.Errorf("sqlite: delete oauth grant: %w", err)
	}
	return nil
}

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

func (s *Store) PurgeOAuthGrants(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM oauth_grants WHERE expires_at<=?`, FormatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge oauth grants: %w", err)
	}
	return nil
}

func scanOAuthGrant(row rowScanner) (oauth.Grant, error) {
	var (
		g                         oauth.Grant
		created, expires, lastUse string
	)
	if err := row.Scan(&g.ID, &g.UserID, &g.ClientID, &g.ClientName, &g.Scope, &g.Resource, &created, &expires, &lastUse); err != nil {
		return oauth.Grant{}, err
	}
	var err error
	if g.CreatedAt, err = ParseTime(created); err != nil {
		return oauth.Grant{}, fmt.Errorf("parse created_at: %w", err)
	}
	if g.ExpiresAt, err = ParseTime(expires); err != nil {
		return oauth.Grant{}, fmt.Errorf("parse expires_at: %w", err)
	}
	if g.LastUsedAt, err = ParseTime(lastUse); err != nil {
		return oauth.Grant{}, fmt.Errorf("parse last_used_at: %w", err)
	}
	return g, nil
}
