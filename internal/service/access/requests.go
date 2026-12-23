package access

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

const (
	// MaxPending caps the requests waiting for an answer, so a flood of outside
	// accounts cannot bury the honest ones deeper than one page.
	MaxPending = 20
	// PendingLifetime is how long a request waits before it is deleted.
	PendingLifetime = 14 * 24 * time.Hour
	// DeclinedLifetime is how long a declined person is remembered, and so kept
	// from asking again.
	DeclinedLifetime = 30 * 24 * time.Hour
	// EventLifetime is how long the admin's decisions are kept.
	EventLifetime = 365 * 24 * time.Hour

	maxEmailLength = 254
)

// RequestStore keeps join requests.
type RequestStore interface {
	// PutJoinRequest stores a request unless maxPending already wait; stored is
	// false then.
	PutJoinRequest(ctx context.Context, req domain.JoinRequest, maxPending int) (stored bool, err error)
	JoinRequest(ctx context.Context, issuer, subject string) (domain.JoinRequest, bool, error)
	PendingJoinRequests(ctx context.Context) ([]domain.JoinRequest, error)
	// ApproveJoinRequest turns a waiting request into the account event.UserID
	// with neither AI nor audio, and links the outside sign-in to it. approved
	// is false when the request is gone or its sign-in belongs to an account by
	// now.
	ApproveJoinRequest(ctx context.Context, id int64, event domain.AccessEvent) (approved bool, err error)
	DeclineJoinRequest(ctx context.Context, id int64, event domain.AccessEvent) (declined bool, err error)
	// PurgeAccess deletes requests and events that are older than the given
	// times.
	PurgeAccess(ctx context.Context, pendingBefore, declinedBefore, eventsBefore time.Time) error
}

// RequestState is where someone who asked to join stands.
type RequestState int

const (
	// RequestNone means they have not asked, or their request lapsed.
	RequestNone RequestState = iota
	// RequestSent means this call stored their request.
	RequestSent
	RequestPending
	RequestDeclined
	// RequestQueueFull means too many others are waiting.
	RequestQueueFull
)

// RequestsOpen reports whether strangers may ask to join.
func (s *Service) RequestsOpen() bool { return s.requests }

// RequestState looks up where the person stands without asking for them.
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

// Request asks to join on behalf of the person behind who. Asking twice, or
// after being declined, changes nothing.
func (s *Service) Request(ctx context.Context, who domain.JoinRequest) (RequestState, error) {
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

// Pending lists the requests that wait for an answer, the oldest first.
func (s *Service) Pending(ctx context.Context) ([]domain.JoinRequest, error) {
	if s.store == nil {
		return nil, nil
	}
	requests, err := s.store.PendingJoinRequests(ctx)
	if err != nil {
		return nil, fmt.Errorf("list join requests: %w", err)
	}
	return requests, nil
}

// Approve gives the person behind request id an account of their own.
func (s *Service) Approve(ctx context.Context, adminID, id int64) error {
	userID, err := newUserID()
	if err != nil {
		return err
	}
	return s.answer(ctx, id, domain.AccessEvent{At: time.Now(), AdminID: adminID, Action: domain.AccessApprove, UserID: userID})
}

// Decline turns request id down. The person cannot ask again until
// DeclinedLifetime has passed.
func (s *Service) Decline(ctx context.Context, adminID, id int64) error {
	return s.answer(ctx, id, domain.AccessEvent{At: time.Now(), AdminID: adminID, Action: domain.AccessDecline})
}

func (s *Service) answer(ctx context.Context, id int64, event domain.AccessEvent) error {
	if s.store == nil {
		return ErrNotFound
	}
	store := s.store.ApproveJoinRequest
	if event.Action == domain.AccessDecline {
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

// Purge deletes requests nobody answered in time, declined ones whose wait is
// over, and old events.
func (s *Service) Purge(ctx context.Context, now time.Time) error {
	if s.store == nil {
		return nil
	}
	if err := s.store.PurgeAccess(ctx, now.Add(-PendingLifetime), now.Add(-DeclinedLifetime), now.Add(-EventLifetime)); err != nil {
		return fmt.Errorf("purge join requests: %w", err)
	}
	return nil
}

// firstUserID starts the IDs of approved accounts. Telegram promises IDs of at
// most 52 bits, so the range up to 2^53 cannot meet one, and JavaScript still
// reads it exactly.
const firstUserID = int64(1) << 52

func newUserID() (int64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, fmt.Errorf("new account ID: %w", err)
	}
	return firstUserID | int64(binary.BigEndian.Uint64(b[:])>>12), nil
}

// cleanEmail keeps what a provider sent from distorting the admin page: other
// providers than Google may let people choose it freely.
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
