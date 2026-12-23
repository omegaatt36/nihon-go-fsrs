// Package access decides who may use the server and what they may use on it.
// Two sources say so: the allowlist in the server's settings, and the accounts
// the admin approved, suspended or limited, which are kept in the database.
package access

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var (
	// ErrNotFound means there is no such request or account.
	ErrNotFound = errors.New("access: not found")
	// ErrAdmin means the change would limit the admin, whom only the server's
	// settings name.
	ErrAdmin = errors.New("access: the admin account cannot be limited")
)

// Allowlist is the server's setting for who may sign in.
type Allowlist interface {
	IsAuthorized(userID int64) bool
	Unrestricted() bool
	IDs() []int64
}

// AccountStore keeps what the admin decided about accounts. Every change is
// stored together with the event that records it.
type AccountStore interface {
	AccountAccess(ctx context.Context, userID int64) (domain.AccountAccess, bool, error)
	AccountAccesses(ctx context.Context) ([]domain.AccountAccess, error)
	KnownUsers(ctx context.Context) ([]int64, error)
	// PutAccountAccess replaces what is stored about access.UserID. With
	// signOut it also ends the account's sessions and sign-in codes, and for a
	// suspended account everything AI assistants hold.
	PutAccountAccess(ctx context.Context, access domain.AccountAccess, event domain.AccessEvent, signOut bool) error
	RecordSignOut(ctx context.Context, event domain.AccessEvent) error
	AccessEvents(ctx context.Context, limit int) ([]domain.AccessEvent, error)
}

// Options are what New needs. Store may be nil for a server that only has an
// allowlist.
type Options struct {
	Allowlist Allowlist
	Store     Store
	// AdminID is zero without an admin.
	AdminID int64
	// Requests lets strangers ask to join.
	Requests bool
}

// Store is everything the service persists.
type Store interface {
	AccountStore
	RequestStore
}

// Service answers whether an account may use the server.
type Service struct {
	allowlist Allowlist
	store     Store
	adminID   int64
	requests  bool
}

// New refuses settings under which taking requests would be pointless or
// unsafe, rather than starting a server that is more open than it looks.
func New(o Options) (*Service, error) {
	if o.Allowlist == nil {
		return nil, errors.New("access: an allowlist is needed")
	}
	if o.Requests {
		switch {
		case o.Store == nil:
			return nil, errors.New("access: join requests need a store")
		case o.Allowlist.Unrestricted():
			return nil, errors.New("join requests need ALLOWED_USER_IDS: without it anyone may already sign in")
		case o.AdminID == 0:
			return nil, errors.New("join requests need ADMIN_USER_ID: nobody could answer them")
		case !o.Allowlist.IsAuthorized(o.AdminID):
			return nil, errors.New("join requests need ADMIN_USER_ID to be in ALLOWED_USER_IDS")
		}
	}
	return &Service{allowlist: o.Allowlist, store: o.Store, adminID: o.AdminID, requests: o.Requests}, nil
}

// Rights are what one account may use.
type Rights struct {
	Allowed bool
	AI      bool
	Audio   bool
}

// Rights looks userID up on every call, so a decision takes effect on the next
// request. A storage failure reads as no rights at all.
func (s *Service) Rights(ctx context.Context, userID int64) Rights {
	unrestricted := s.allowlist.Unrestricted()
	if userID < 0 {
		return Rights{Allowed: unrestricted, Audio: unrestricted}
	}
	rights := s.configured(userID)
	if s.store == nil || s.isAdmin(userID) {
		return rights
	}
	decided, ok, err := s.store.AccountAccess(ctx, userID)
	if err != nil {
		slog.ErrorContext(ctx, "account access lookup failed; refusing", "user_id", userID, "error", err)
		return Rights{}
	}
	if !ok {
		return rights
	}
	if !decided.SuspendedAt.IsZero() || !rights.Allowed && decided.ApprovedAt.IsZero() {
		return Rights{}
	}
	return Rights{Allowed: true, AI: decided.AI, Audio: decided.Audio}
}

// configured is what the settings alone give userID. AI costs the operator
// money, so an open server keeps it to the admin.
func (s *Service) configured(userID int64) Rights {
	listed := s.allowlist.IsAuthorized(userID)
	return Rights{Allowed: listed, AI: listed && (!s.allowlist.Unrestricted() || s.isAdmin(userID)), Audio: listed}
}

func (s *Service) isAdmin(userID int64) bool { return s.adminID != 0 && userID == s.adminID }

// Allowed reports whether userID may use the server at all.
func (s *Service) Allowed(ctx context.Context, userID int64) bool {
	return s.Rights(ctx, userID).Allowed
}

// Unrestricted reports whether anyone may sign in, guests included.
func (s *Service) Unrestricted() bool { return s.allowlist.Unrestricted() }

// Account is one row of the admin page.
type Account struct {
	domain.AccountAccess
	Admin bool
	// Listed says the server's settings let the account in.
	Listed bool
}

// maxAccounts bounds the admin page of a server open to anyone.
const maxAccounts = 200

// Accounts lists every account that may use the server or was suspended, the
// admin first.
func (s *Service) Accounts(ctx context.Context) ([]Account, error) {
	if s.store == nil {
		return nil, nil
	}
	decided, err := s.store.AccountAccesses(ctx)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	learners, err := s.store.KnownUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list learners: %w", err)
	}
	byID := make(map[int64]domain.AccountAccess, len(decided))
	ids := slices.Concat(s.allowlist.IDs(), learners)
	for _, a := range decided {
		byID[a.UserID] = a
		ids = append(ids, a.UserID)
	}
	slices.Sort(ids)
	var accounts []Account
	for _, id := range slices.Compact(ids) {
		configured := s.configured(id)
		access, ok := byID[id]
		if id < 0 || !configured.Allowed && !ok {
			continue
		}
		if !ok || s.isAdmin(id) {
			access = domain.AccountAccess{UserID: id, AI: configured.AI, Audio: configured.Audio}
		}
		accounts = append(accounts, Account{AccountAccess: access, Admin: s.isAdmin(id), Listed: configured.Allowed})
	}
	slices.SortStableFunc(accounts, func(a, b Account) int {
		switch {
		case a.Admin == b.Admin:
			return 0
		case a.Admin:
			return -1
		default:
			return 1
		}
	})
	return accounts[:min(len(accounts), maxAccounts)], nil
}

// Suspend shuts userID out at once: its sessions, notifications, sign-in codes
// and everything it gave AI assistants end with it.
func (s *Service) Suspend(ctx context.Context, adminID, userID int64) error {
	return s.change(ctx, adminID, userID, domain.AccessSuspend, func(a *domain.AccountAccess, now time.Time) { a.SuspendedAt = now })
}

// Restore lets a suspended account sign in again, with the rights it had.
func (s *Service) Restore(ctx context.Context, adminID, userID int64) error {
	return s.change(ctx, adminID, userID, domain.AccessRestore, func(a *domain.AccountAccess, _ time.Time) { a.SuspendedAt = time.Time{} })
}

// SetAI lets userID use the AI features, or stops them.
func (s *Service) SetAI(ctx context.Context, adminID, userID int64, on bool) error {
	action := domain.AccessAIOff
	if on {
		action = domain.AccessAIOn
	}
	return s.change(ctx, adminID, userID, action, func(a *domain.AccountAccess, _ time.Time) { a.AI = on })
}

// SetAudio lets userID play the server's audio clips, or stops them.
func (s *Service) SetAudio(ctx context.Context, adminID, userID int64, on bool) error {
	action := domain.AccessAudioOff
	if on {
		action = domain.AccessAudioOn
	}
	return s.change(ctx, adminID, userID, action, func(a *domain.AccountAccess, _ time.Time) { a.Audio = on })
}

// SignOut ends every session of userID. They can sign in again.
func (s *Service) SignOut(ctx context.Context, adminID, userID int64) error {
	if _, err := s.current(ctx, userID); err != nil {
		return err
	}
	event := domain.AccessEvent{At: time.Now(), AdminID: adminID, Action: domain.AccessSignOut, UserID: userID}
	if err := s.store.RecordSignOut(ctx, event); err != nil {
		return fmt.Errorf("sign out account: %w", err)
	}
	logChange(ctx, event)
	return nil
}

func (s *Service) change(ctx context.Context, adminID, userID int64, action domain.AccessAction, edit func(*domain.AccountAccess, time.Time)) error {
	access, err := s.current(ctx, userID)
	if err != nil {
		return err
	}
	now := time.Now()
	edit(&access, now)
	event := domain.AccessEvent{At: now, AdminID: adminID, Action: action, UserID: userID}
	if err := s.store.PutAccountAccess(ctx, access, event, action == domain.AccessSuspend); err != nil {
		return fmt.Errorf("change account access: %w", err)
	}
	logChange(ctx, event)
	return nil
}

// current is what applies to userID now, as a record that can be changed and
// stored. An account the admin never touched starts from the settings.
func (s *Service) current(ctx context.Context, userID int64) (domain.AccountAccess, error) {
	if s.isAdmin(userID) {
		return domain.AccountAccess{}, ErrAdmin
	}
	if s.store == nil || userID < 0 {
		return domain.AccountAccess{}, ErrNotFound
	}
	access, ok, err := s.store.AccountAccess(ctx, userID)
	if err != nil {
		return domain.AccountAccess{}, fmt.Errorf("read account access: %w", err)
	}
	if ok {
		return access, nil
	}
	configured := s.configured(userID)
	if !configured.Allowed {
		return domain.AccountAccess{}, ErrNotFound
	}
	return domain.AccountAccess{UserID: userID, AI: configured.AI, Audio: configured.Audio}, nil
}

// Events are the admin's latest decisions, newest first.
func (s *Service) Events(ctx context.Context, limit int) ([]domain.AccessEvent, error) {
	if s.store == nil {
		return nil, nil
	}
	events, err := s.store.AccessEvents(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list access events: %w", err)
	}
	return events, nil
}

// logChange leaves the email address out: logs travel further than the
// database does.
func logChange(ctx context.Context, e domain.AccessEvent) {
	slog.InfoContext(ctx, "account access changed", "action", e.Action, "admin_id", e.AdminID, "user_id", e.UserID)
}
