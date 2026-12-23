package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	accountColumns     = `user_id, approved_at, suspended_at, ai, audio`
	joinRequestColumns = `id, issuer, subject, email, email_verified, requested_at, declined_at`
)

// AccountAccess returns what the admin decided about userID; ok is false when
// they decided nothing.
func (s *Store) AccountAccess(ctx context.Context, userID int64) (domain.AccountAccess, bool, error) {
	a, err := scanAccountAccess(s.db.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE user_id=?`, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AccountAccess{}, false, nil
	}
	if err != nil {
		return domain.AccountAccess{}, false, fmt.Errorf("sqlite: account access: %w", err)
	}
	return a, true, nil
}

// AccountAccesses lists every account the admin decided about, by ID.
func (s *Store) AccountAccesses(ctx context.Context) ([]domain.AccountAccess, error) {
	accounts, err := queryAll(ctx, s.db, scanAccountAccess, `SELECT `+accountColumns+` FROM accounts ORDER BY user_id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list account access: %w", err)
	}
	return accounts, nil
}

// PutAccountAccess replaces what is stored about a.UserID and records event.
// With signOut it also deletes every credential the account holds, in the same
// transaction, so a suspended account cannot keep one.
func (s *Store) PutAccountAccess(ctx context.Context, a domain.AccountAccess, event domain.AccessEvent, signOut bool) error {
	return s.inTx(ctx, "put account access", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO accounts(`+accountColumns+`) VALUES(?,?,?,?,?)
			ON CONFLICT(user_id) DO UPDATE SET approved_at=excluded.approved_at, suspended_at=excluded.suspended_at, ai=excluded.ai, audio=excluded.audio`,
			a.UserID, nullTime(a.ApprovedAt), nullTime(a.SuspendedAt), a.AI, a.Audio); err != nil {
			return err
		}
		if signOut {
			for _, table := range []string{"sessions", "sign_in_codes", "access_tokens", "oauth_grants"} {
				if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id=?`, a.UserID); err != nil {
					return err
				}
			}
		}
		return putAccessEvent(ctx, tx, event)
	})
}

// RecordSignOut deletes the sessions and pending sign-in codes of event.UserID
// and records event.
func (s *Store) RecordSignOut(ctx context.Context, event domain.AccessEvent) error {
	return s.inTx(ctx, "sign out account", func(tx *sql.Tx) error {
		for _, table := range []string{"sessions", "sign_in_codes"} {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE user_id=?`, event.UserID); err != nil {
				return err
			}
		}
		return putAccessEvent(ctx, tx, event)
	})
}

// AccessEvents lists the admin's latest decisions, newest first.
func (s *Store) AccessEvents(ctx context.Context, limit int) ([]domain.AccessEvent, error) {
	events, err := queryAll(ctx, s.db, func(row rowScanner) (domain.AccessEvent, error) {
		var (
			e  domain.AccessEvent
			at string
		)
		if err := row.Scan(&at, &e.AdminID, &e.Action, &e.UserID, &e.Label); err != nil {
			return domain.AccessEvent{}, err
		}
		var err error
		e.At, err = parseTime(at)
		return e, err
	}, `SELECT at, admin_id, action, user_id, label FROM access_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list access events: %w", err)
	}
	return events, nil
}

// PutJoinRequest stores a request unless maxPending already wait or the person
// already asked; stored is false then.
func (s *Store) PutJoinRequest(ctx context.Context, req domain.JoinRequest, maxPending int) (stored bool, err error) {
	result, err := s.db.ExecContext(ctx,
		`INSERT INTO join_requests(issuer, subject, email, email_verified, requested_at)
		SELECT ?,?,?,?,? WHERE (SELECT COUNT(*) FROM join_requests WHERE declined_at IS NULL) < ?
		ON CONFLICT(issuer, subject) DO NOTHING`,
		req.Issuer, req.Subject, req.Email, req.EmailVerified, formatTime(req.RequestedAt), maxPending)
	if err != nil {
		return false, fmt.Errorf("sqlite: put join request: %w", err)
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("sqlite: put join request: %w", err)
	}
	return n > 0, nil
}

// JoinRequest finds the request made with an outside sign-in, declined ones
// included.
func (s *Store) JoinRequest(ctx context.Context, issuer, subject string) (domain.JoinRequest, bool, error) {
	req, err := scanJoinRequest(s.db.QueryRowContext(ctx, `SELECT `+joinRequestColumns+` FROM join_requests WHERE issuer=? AND subject=?`, issuer, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.JoinRequest{}, false, nil
	}
	if err != nil {
		return domain.JoinRequest{}, false, fmt.Errorf("sqlite: join request: %w", err)
	}
	return req, true, nil
}

// PendingJoinRequests lists the requests that wait for an answer, the oldest
// first.
func (s *Store) PendingJoinRequests(ctx context.Context) ([]domain.JoinRequest, error) {
	requests, err := queryAll(ctx, s.db, scanJoinRequest, `SELECT `+joinRequestColumns+` FROM join_requests WHERE declined_at IS NULL ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list join requests: %w", err)
	}
	return requests, nil
}

// ApproveJoinRequest turns a waiting request into the account event.UserID,
// which starts with neither AI nor audio, and links its outside sign-in to it.
// approved is false when the request is gone, or when its sign-in was linked to
// an account in the meantime, which settles it.
func (s *Store) ApproveJoinRequest(ctx context.Context, id int64, event domain.AccessEvent) (approved bool, err error) {
	err = s.inTx(ctx, "approve join request", func(tx *sql.Tx) error {
		req, err := scanJoinRequest(tx.QueryRowContext(ctx, `DELETE FROM join_requests WHERE id=? AND declined_at IS NULL RETURNING `+joinRequestColumns, id))
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx,
			`INSERT INTO identities(user_id, issuer, subject, label, linked_at) VALUES(?,?,?,?,?) ON CONFLICT(issuer, subject) DO NOTHING`,
			event.UserID, req.Issuer, req.Subject, req.Email, formatTime(event.At))
		if err != nil {
			return err
		}
		if linked, err := result.RowsAffected(); err != nil || linked == 0 {
			return err
		}
		// A plain insert: an ID that is somehow taken must fail, not take over
		// that account.
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts(user_id, approved_at, ai, audio) VALUES(?,?,0,0)`, event.UserID, formatTime(event.At)); err != nil {
			return err
		}
		event.Label = req.Email
		approved = true
		return putAccessEvent(ctx, tx, event)
	})
	return approved && err == nil, err
}

// DeclineJoinRequest marks a waiting request as declined, which keeps the
// person from asking again until it is purged.
func (s *Store) DeclineJoinRequest(ctx context.Context, id int64, event domain.AccessEvent) (declined bool, err error) {
	err = s.inTx(ctx, "decline join request", func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `UPDATE join_requests SET declined_at=? WHERE id=? AND declined_at IS NULL RETURNING email`, formatTime(event.At), id).Scan(&event.Label)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		declined = true
		return putAccessEvent(ctx, tx, event)
	})
	return declined && err == nil, err
}

// PurgeAccess deletes waiting requests, declined requests and events that are
// older than the given times.
func (s *Store) PurgeAccess(ctx context.Context, pendingBefore, declinedBefore, eventsBefore time.Time) error {
	return s.inTx(ctx, "purge access", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM join_requests WHERE declined_at IS NULL AND requested_at<? OR declined_at<?`, formatTime(pendingBefore), formatTime(declinedBefore)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `DELETE FROM access_events WHERE at<?`, formatTime(eventsBefore))
		return err
	})
}

func putAccessEvent(ctx context.Context, tx *sql.Tx, e domain.AccessEvent) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO access_events(at, admin_id, action, user_id, label) VALUES(?,?,?,?,?)`, formatTime(e.At), e.AdminID, e.Action, e.UserID, e.Label)
	return err
}

func scanAccountAccess(row rowScanner) (domain.AccountAccess, error) {
	var (
		a                   domain.AccountAccess
		approved, suspended sql.NullString
	)
	if err := row.Scan(&a.UserID, &approved, &suspended, &a.AI, &a.Audio); err != nil {
		return domain.AccountAccess{}, err
	}
	var err error
	if a.ApprovedAt, err = parseNullTime(approved); err != nil {
		return domain.AccountAccess{}, fmt.Errorf("parse approved_at: %w", err)
	}
	if a.SuspendedAt, err = parseNullTime(suspended); err != nil {
		return domain.AccountAccess{}, fmt.Errorf("parse suspended_at: %w", err)
	}
	return a, nil
}

func scanJoinRequest(row rowScanner) (domain.JoinRequest, error) {
	var (
		req       domain.JoinRequest
		requested string
		declined  sql.NullString
	)
	if err := row.Scan(&req.ID, &req.Issuer, &req.Subject, &req.Email, &req.EmailVerified, &requested, &declined); err != nil {
		return domain.JoinRequest{}, err
	}
	var err error
	if req.RequestedAt, err = parseTime(requested); err != nil {
		return domain.JoinRequest{}, fmt.Errorf("parse requested_at: %w", err)
	}
	if req.DeclinedAt, err = parseNullTime(declined); err != nil {
		return domain.JoinRequest{}, fmt.Errorf("parse declined_at: %w", err)
	}
	return req, nil
}

// inTx runs change in a transaction that commits only when it returns nil.
func (s *Store) inTx(ctx context.Context, what string, change func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: %s: %w", what, err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return fmt.Errorf("sqlite: %s: %w", what, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: %s: %w", what, err)
	}
	return nil
}

func queryAll[T any](ctx context.Context, db *sql.DB, scan func(rowScanner) (T, error), query string, args ...any) ([]T, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []T
	for rows.Next() {
		one, err := scan(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, one)
	}
	return all, rows.Err()
}
