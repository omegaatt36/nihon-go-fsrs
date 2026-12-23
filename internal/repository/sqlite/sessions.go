package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const sessionColumns = `id, user_id, name, created_at, last_used_at, expires_at, idle_seconds`

// PutSession stores a session keyed by the hash of its cookie.
func (s *Store) PutSession(ctx context.Context, session domain.Session, tokenHash string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions(token_hash, `+sessionColumns+`) VALUES(?,?,?,?,?,?,?,?)`,
		tokenHash, session.ID, session.UserID, session.Name, formatTime(session.CreatedAt), formatTime(session.LastUsedAt),
		formatTime(session.ExpiresAt), int64(session.IdleLimit/time.Second))
	if err != nil {
		return fmt.Errorf("sqlite: put session: %w", err)
	}
	return nil
}

// Session returns the live session a cookie hash belongs to; ok is false when
// it is unknown or already expired at now.
func (s *Store) Session(ctx context.Context, tokenHash string, now time.Time) (domain.Session, bool, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE token_hash=? AND expires_at>?`, tokenHash, formatTime(now))
	session, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Session{}, false, nil
	}
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("sqlite: session: %w", err)
	}
	return session, true, nil
}

// UserSessions lists userID's live sessions, the last used first.
func (s *Store) UserSessions(ctx context.Context, userID int64, now time.Time) ([]domain.Session, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE user_id=? AND expires_at>? ORDER BY last_used_at DESC, id`, userID, formatTime(now))
	if err != nil {
		return nil, fmt.Errorf("sqlite: list sessions: %w", err)
	}
	defer rows.Close()
	var sessions []domain.Session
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

// TouchSession records that session id was used at, moving its end to expiresAt.
func (s *Store) TouchSession(ctx context.Context, id string, at, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_used_at=?, expires_at=? WHERE id=?`, formatTime(at), formatTime(expiresAt), id); err != nil {
		return fmt.Errorf("sqlite: touch session: %w", err)
	}
	return nil
}

// DeleteSession deletes userID's session id; deleted is false when they have
// no such session.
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

// DeleteOtherSessions deletes every session of userID except keepID.
func (s *Store) DeleteOtherSessions(ctx context.Context, userID int64, keepID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id=? AND id<>?`, userID, keepID); err != nil {
		return fmt.Errorf("sqlite: delete other sessions: %w", err)
	}
	return nil
}

// PurgeSessions deletes every session that expired at or before now.
func (s *Store) PurgeSessions(ctx context.Context, now time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at<=?`, formatTime(now)); err != nil {
		return fmt.Errorf("sqlite: purge sessions: %w", err)
	}
	return nil
}

func scanSession(row rowScanner) (domain.Session, error) {
	var (
		session                    domain.Session
		created, lastUsed, expires string
		idleSeconds                int64
	)
	if err := row.Scan(&session.ID, &session.UserID, &session.Name, &created, &lastUsed, &expires, &idleSeconds); err != nil {
		return domain.Session{}, err
	}
	var err error
	if session.CreatedAt, err = parseTime(created); err != nil {
		return domain.Session{}, fmt.Errorf("parse created_at: %w", err)
	}
	if session.LastUsedAt, err = parseTime(lastUsed); err != nil {
		return domain.Session{}, fmt.Errorf("parse last_used_at: %w", err)
	}
	if session.ExpiresAt, err = parseTime(expires); err != nil {
		return domain.Session{}, fmt.Errorf("parse expires_at: %w", err)
	}
	session.IdleLimit = time.Duration(idleSeconds) * time.Second
	return session, nil
}
