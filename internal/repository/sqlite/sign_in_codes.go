package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
)

var _ otp.Codes = (*Store)(nil)

// PutCode stores a sign-in code for userID, replacing the one they had pending.
func (s *Store) PutCode(ctx context.Context, codeHash string, userID int64, expiresAt time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sign_in_codes(user_id, code_hash, expires_at) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET code_hash=excluded.code_hash, expires_at=excluded.expires_at`,
		userID, codeHash, formatTime(expiresAt))
	if err != nil {
		return fmt.Errorf("sqlite: put sign-in code: %w", err)
	}
	return nil
}

// TakeCode removes a sign-in code and returns its user; ok is false when it is
// unknown, already used or expired at now.
func (s *Store) TakeCode(ctx context.Context, codeHash string, now time.Time) (userID int64, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `DELETE FROM sign_in_codes WHERE code_hash=? AND expires_at>? RETURNING user_id`, codeHash, formatTime(now)).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: take sign-in code: %w", err)
	}
	return userID, true, nil
}
