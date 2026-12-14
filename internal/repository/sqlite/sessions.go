package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// PutSession stores a session keyed by the hash of its token.
func (s *Store) PutSession(ctx context.Context, tokenHash string, userID int64, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO sessions(token_hash, user_id, expires_at) VALUES(?,?,?)`, tokenHash, userID, formatTime(expiresAt)); err != nil {
		return fmt.Errorf("sqlite: put session: %w", err)
	}
	return nil
}

// SessionUser returns the user a live session belongs to; ok is false when the
// session is unknown or already expired at now.
func (s *Store) SessionUser(ctx context.Context, tokenHash string, now time.Time) (userID int64, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT user_id FROM sessions WHERE token_hash=? AND expires_at>?`, tokenHash, formatTime(now)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: session user: %w", err)
	}
	return userID, true, nil
}

// PurgeSessions deletes every session that expired at or before now.
func (s *Store) PurgeSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=?`, formatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge sessions: %w", err)
	}
	return nil
}
