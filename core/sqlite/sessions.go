package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
)

const sessionColumns = `id, user_id, name, created_at, last_used_at, expires_at, idle_seconds`

func (s *Store) PutSession(ctx context.Context, session access.Session, tokenHash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, `+sessionColumns+`) VALUES(?,?,?,?,?,?,?,?)`,
		tokenHash, session.ID, session.UserID, session.Name, FormatTime(session.CreatedAt), FormatTime(session.LastUsedAt),
		FormatTime(session.ExpiresAt), int64(session.IdleLimit/time.Second))
	if err != nil {
		return fmt.Errorf("sqlite: put session: %w", err)
	}
	return nil
}

func (s *Store) Session(ctx context.Context, tokenHash string, now time.Time) (access.Session, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE token_hash=? AND expires_at>?`, tokenHash, FormatTime(now))
	session, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return access.Session{}, false, nil
	}
	if err != nil {
		return access.Session{}, false, fmt.Errorf("sqlite: session: %w", err)
	}
	return session, true, nil
}

func (s *Store) UserSessions(ctx context.Context, userID int64, now time.Time) ([]access.Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE user_id=? AND expires_at>? ORDER BY last_used_at DESC, id`, userID, FormatTime(now))
	if err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	defer rows.Close()
	var sessions []access.Session
	for rows.Next() {
		session, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("sqlite: scan session: %w", err)
		}
		sessions = append(sessions, session)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	return sessions, nil
}

func (s *Store) TouchSession(ctx context.Context, id string, at, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_used_at=?, expires_at=? WHERE id=?`, FormatTime(at), FormatTime(expiresAt), id); err != nil {
		return fmt.Errorf("sqlite: touch session: %w", err)
	}
	return nil
}

func (s *Store) DeleteSession(ctx context.Context, userID int64, id string) (deleted bool, err error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("sqlite: delete session: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: delete session: %w", err)
	}
	return n > 0, nil
}

func (s *Store) DeleteOtherSessions(ctx context.Context, userID int64, keepID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=? AND id<>?`, userID, keepID); err != nil {
		return fmt.Errorf("sqlite: delete other sessions: %w", err)
	}
	return nil
}

func (s *Store) PurgeSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=?`, FormatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge sessions: %w", err)
	}
	return nil
}

func scanSession(row rowScanner) (access.Session, error) {
	var (
		session                    access.Session
		created, lastUsed, expires string
		idleSeconds                int64
	)
	if err := row.Scan(&session.ID, &session.UserID, &session.Name, &created, &lastUsed, &expires, &idleSeconds); err != nil {
		return access.Session{}, err
	}
	var err error
	if session.CreatedAt, err = ParseTime(created); err != nil {
		return access.Session{}, fmt.Errorf("parse created_at: %w", err)
	}
	if session.LastUsedAt, err = ParseTime(lastUsed); err != nil {
		return access.Session{}, fmt.Errorf("parse last_used_at: %w", err)
	}
	if session.ExpiresAt, err = ParseTime(expires); err != nil {
		return access.Session{}, fmt.Errorf("parse expires_at: %w", err)
	}
	session.IdleLimit = time.Duration(idleSeconds) * time.Second
	return session, nil
}
