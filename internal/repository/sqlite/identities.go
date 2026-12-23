package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// LinkIdentity links an outside sign-in to id.UserID, or refreshes the label of
// one already linked there. linked is false when it belongs to another learner.
func (s *Store) LinkIdentity(ctx context.Context, id domain.Identity) (linked bool, err error) {
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO identities(user_id, issuer, subject, label, linked_at) VALUES(?,?,?,?,?)
		ON CONFLICT(issuer, subject) DO UPDATE SET label=excluded.label WHERE user_id=excluded.user_id`,
		id.UserID, id.Issuer, id.Subject, id.Label, formatTime(id.LinkedAt))
	if err != nil {
		return false, fmt.Errorf("sqlite: link identity: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: link identity: %w", err)
	}
	return n > 0, nil
}

// IdentityUser returns the learner an outside sign-in is linked to; ok is false
// when it is linked to nobody.
func (s *Store) IdentityUser(ctx context.Context, issuer, subject string) (userID int64, ok bool, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT user_id FROM identities WHERE issuer=? AND subject=?`, issuer, subject).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("sqlite: read identity: %w", err)
	}
	return userID, true, nil
}

// UserIdentities lists the outside sign-ins linked to a learner, oldest first.
func (s *Store) UserIdentities(ctx context.Context, userID int64) ([]domain.Identity, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, issuer, subject, label, linked_at FROM identities WHERE user_id=? ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list identities: %w", err)
	}
	defer rows.Close()
	var identities []domain.Identity
	for rows.Next() {
		id := domain.Identity{UserID: userID}
		var linkedAt string
		if err := rows.Scan(&id.ID, &id.Issuer, &id.Subject, &id.Label, &linkedAt); err != nil {
			return nil, fmt.Errorf("sqlite: list identities: %w", err)
		}
		if id.LinkedAt, err = time.Parse(time.RFC3339, linkedAt); err != nil {
			return nil, fmt.Errorf("sqlite: list identities: %w", err)
		}
		identities = append(identities, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list identities: %w", err)
	}
	return identities, nil
}

// UnlinkIdentity removes one of a learner's outside sign-ins; removed is false
// when they have none with that ID.
func (s *Store) UnlinkIdentity(ctx context.Context, userID, id int64) (removed bool, err error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM identities WHERE user_id=? AND id=?`, userID, id)
	if err != nil {
		return false, fmt.Errorf("sqlite: unlink identity: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: unlink identity: %w", err)
	}
	return n > 0, nil
}
