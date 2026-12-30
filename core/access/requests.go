package access

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

const (
	MaxPending       = 20
	PendingLifetime  = 14 * 24 * time.Hour
	DeclinedLifetime = 30 * 24 * time.Hour
	EventLifetime    = 365 * 24 * time.Hour

	maxEmailLength = 254
)

// RequestStore keeps the join requests.
type RequestStore interface {
	// PutJoinRequest reports false when maxPending requests already wait.
	PutJoinRequest(ctx context.Context, req JoinRequest, maxPending int) (stored bool, err error)
	JoinRequest(ctx context.Context, issuer, subject string) (JoinRequest, bool, error)
	PendingJoinRequests(ctx context.Context) ([]JoinRequest, error)
	// ApproveJoinRequest opens the account event.UserID and links the person's sign-in
	// account to it. It reports false for a request that no longer waits.
	ApproveJoinRequest(ctx context.Context, id int64, event Event) (approved bool, err error)
	DeclineJoinRequest(ctx context.Context, id int64, event Event) (declined bool, err error)
	PurgeAccess(ctx context.Context, pendingBefore, declinedBefore, eventsBefore time.Time) error
}

// RequestState is what became of a person's wish to join.
type RequestState int

const (
	RequestNone RequestState = iota
	RequestSent
	RequestPending
	RequestDeclined
	RequestQueueFull
)

func (s *Service) RequestsOpen() bool { return s.requests }

// RequestState looks up a request without making one.
func (s *Service) RequestState(ctx context.Context, issuer, subject string) (RequestState, error) {
	if !s.requests {
		return RequestNone, nil
	}
	req, ok, err := s.store.JoinRequest(ctx, issuer, subject)
	switch {
	case err != nil:
		return RequestNone, fmt.Errorf("look up join request: %w", err)
	case !ok:
		return RequestNone, nil
	case req.DeclinedAt.IsZero():
		return RequestPending, nil
	default:
		return RequestDeclined, nil
	}
}

// Request files a request, unless the person already has one.
func (s *Service) Request(ctx context.Context, who JoinRequest) (RequestState, error) {
	if !s.requests {
		return RequestNone, nil
	}
	if err := s.Purge(ctx, time.Now()); err != nil {
		return RequestNone, err
	}
	state, err := s.RequestState(ctx, who.Issuer, who.Subject)
	if err != nil || state != RequestNone {
		return state, err
	}
	who.Email = cleanEmail(who.Email)
	who.RequestedAt = time.Now()
	stored, err := s.store.PutJoinRequest(ctx, who, MaxPending)
	if err != nil {
		return RequestNone, fmt.Errorf("store join request: %w", err)
	}
	if !stored {
		return RequestQueueFull, nil
	}
	return RequestSent, nil
}

func (s *Service) Pending(ctx context.Context) ([]JoinRequest, error) {
	if s.store == nil {
		return nil, nil
	}
	requests, err := s.store.PendingJoinRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list join requests: %w", err)
	}
	return requests, nil
}

// Approve opens a new account for the person, without AI or audio.
func (s *Service) Approve(ctx context.Context, adminID, id int64) error {
	userID, err := newUserID()
	if err != nil {
		return err
	}
	return s.answer(ctx, id, Event{At: time.Now(), AdminID: adminID, Action: ActionApprove, UserID: userID})
}

func (s *Service) Decline(ctx context.Context, adminID, id int64) error {
	return s.answer(ctx, id, Event{At: time.Now(), AdminID: adminID, Action: ActionDecline})
}

func (s *Service) answer(ctx context.Context, id int64, event Event) error {
	if s.store == nil {
		return ErrNotFound
	}
	store := s.store.ApproveJoinRequest
	if event.Action == ActionDecline {
		store = s.store.DeclineJoinRequest
	}
	found, err := store(ctx, id, event)
	if err != nil {
		return fmt.Errorf("%s join request: %w", event.Action, err)
	}
	if !found {
		return ErrNotFound
	}
	logChange(ctx, event)
	return nil
}

// Purge deletes old requests and events.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	if s.store == nil {
		return nil
	}
	if err := s.store.PurgeAccess(ctx, now.Add(-PendingLifetime), now.Add(-DeclinedLifetime), now.Add(-EventLifetime)); err != nil {
		return fmt.Errorf("purge join requests: %w", err)
	}
	return nil
}

const firstUserID = int64(1) << 52

func newUserID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("new account ID: %w", err)
	}
	return firstUserID | int64(binary.BigEndian.Uint64(b[:])>>12), nil
}

func cleanEmail(email string) string {
	email = strings.Map(func(r rune) rune {
		if r <= ' ' || r > '~' && r < 0xa1 || r >= 0x200b && r <= 0x206f || r == 0xfeff {
			return -1
		}
		return r
	}, email)
	if runes := []rune(email); len(runes) > maxEmailLength {
		return string(runes[:maxEmailLength])
	}
	return email
}
