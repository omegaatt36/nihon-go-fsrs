package sqlite

import (
	"context"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// PushKey returns the private key that identifies this server to push services,
// keeping candidate as that key when there is none yet.
func (s *Store) PushKey(ctx context.Context, candidate []byte) ([]byte, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO push_key(id, private_key) VALUES(1,?) ON CONFLICT(id) DO NOTHING`, candidate); err != nil {
		return nil, fmt.Errorf("sqlite: keep push key: %w", err)
	}
	var key []byte
	if err := s.db.QueryRowContext(ctx, `SELECT private_key FROM push_key WHERE id=1`).Scan(&key); err != nil {
		return nil, fmt.Errorf("sqlite: read push key: %w", err)
	}
	return key, nil
}

// PutPushSubscription stores the subscription of a device, replacing the one it
// had. A browser that signed in again brings its endpoint to the new session.
func (s *Store) PutPushSubscription(ctx context.Context, sub domain.PushSubscription) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: put push subscription: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE session_id=? OR endpoint=?`, sub.SessionID, sub.Endpoint); err != nil {
		return fmt.Errorf("sqlite: replace push subscription: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO push_subscriptions(session_id, user_id, endpoint, p256dh, auth) VALUES(?,?,?,?,?)`,
		sub.SessionID, sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth); err != nil {
		return fmt.Errorf("sqlite: put push subscription: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: put push subscription: %w", err)
	}
	return nil
}

// PushSubscriptions lists the devices of userID that receive notifications and
// are still signed in at now.
func (s *Store) PushSubscriptions(ctx context.Context, userID int64, now time.Time) ([]domain.PushSubscription, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT p.session_id, p.endpoint, p.p256dh, p.auth FROM push_subscriptions p JOIN sessions s ON s.id=p.session_id
		WHERE p.user_id=? AND s.expires_at>? ORDER BY p.session_id`, userID, formatTime(now))
	if err != nil {
		return nil, fmt.Errorf("sqlite: list push subscriptions: %w", err)
	}
	defer rows.Close()
	var subs []domain.PushSubscription
	for rows.Next() {
		sub := domain.PushSubscription{UserID: userID}
		if err := rows.Scan(&sub.SessionID, &sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			return nil, fmt.Errorf("sqlite: list push subscriptions: %w", err)
		}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: list push subscriptions: %w", err)
	}
	return subs, nil
}

// DeletePushSubscription removes the subscription of one device. Endpoint, when
// not empty, must still be the one it has, so a slow answer about an old one
// does not remove its replacement.
func (s *Store) DeletePushSubscription(ctx context.Context, sessionID, endpoint string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE session_id=? AND (?='' OR endpoint=?)`, sessionID, endpoint, endpoint); err != nil {
		return fmt.Errorf("sqlite: delete push subscription: %w", err)
	}
	return nil
}
