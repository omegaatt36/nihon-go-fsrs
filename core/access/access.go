// Package access decides who may use a server and what for: an allowlist, plus what an
// admin approved, limited or suspended. It holds no cache, so a decision works on the
// next request.
package access

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"
)

var (
	ErrNotFound = errors.New("access: not found")
	ErrAdmin    = errors.New("access: the admin account cannot be limited")
)

// Allowlist holds the accounts the operator let in by configuration.
type Allowlist interface {
	IsAuthorized(userID int64) bool
	// Unrestricted reports that the server is open to anyone, guests included.
	Unrestricted() bool
	IDs() []int64
}

// AccountStore keeps the decisions about accounts.
type AccountStore interface {
	AccountAccess(ctx context.Context, userID int64) (Decision, bool, error)
	AccountAccesses(ctx context.Context) ([]Decision, error)
	// KnownUsers returns the accounts that have progress.
	KnownUsers(ctx context.Context) ([]int64, error)
	// PutAccountAccess saves the decision and the event together, and with signOut also
	// ends the account's sessions and tokens.
	PutAccountAccess(ctx context.Context, access Decision, event Event, signOut bool) error
	RecordSignOut(ctx context.Context, event Event) error
	AccessEvents(ctx context.Context, limit int) ([]Event, error)
}

type Options struct {
	Allowlist Allowlist
	// Store is optional. Without it, the allowlist alone decides.
	Store Store
	// AdminID is zero for a server without an admin.
	AdminID int64
	// Requests lets strangers ask to join. It needs a store, and an admin who is on the
	// allowlist.
	Requests bool
}

type Store interface {
	AccountStore
	RequestStore
}

// Service answers who may do what. It is safe for concurrent use.
type Service struct {
	allowlist Allowlist
	store     Store
	adminID   int64
	requests  bool
}

func New(o Options) (*Service, error) {
	if o.Allowlist == nil {
		return nil, errors.New("access: an allowlist is needed")
	}
	if o.Requests {
		switch {
		case o.Store == nil:
			return nil, errors.New("access: join requests need a store")
		case o.Allowlist.Unrestricted():
			return nil, errors.New("access: join requests need an allowlist: without one anyone may already sign in")
		case o.AdminID == 0:
			return nil, errors.New("access: join requests need an admin: nobody could answer them")
		case !o.Allowlist.IsAuthorized(o.AdminID):
			return nil, errors.New("access: join requests need the admin to be on the allowlist")
		}
	}
	return &Service{allowlist: o.Allowlist, store: o.Store, adminID: o.AdminID, requests: o.Requests}, nil
}

// Rights is what an account may do now.
type Rights struct {
	Allowed bool
	AI      bool
	Audio   bool
}

// Rights gives nothing when the store cannot be read. Guests have negative user IDs.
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

func (s *Service) configured(userID int64) Rights {
	listed := s.allowlist.IsAuthorized(userID)
	return Rights{Allowed: listed, AI: listed && (!s.allowlist.Unrestricted() || s.isAdmin(userID)), Audio: listed}
}

func (s *Service) isAdmin(userID int64) bool { return s.adminID != 0 && userID == s.adminID }

func (s *Service) Allowed(ctx context.Context, userID int64) bool {
	return s.Rights(ctx, userID).Allowed
}

func (s *Service) Unrestricted() bool { return s.allowlist.Unrestricted() }

// Account is an account the server knows, for the admin's page.
type Account struct {
	Decision
	Admin bool
	// Listed is true for an account the allowlist lets in.
	Listed bool
}

const maxAccounts = 200

// Accounts lists the admin first and leaves out guests.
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
	byID := make(map[int64]Decision, len(decided))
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
			access = Decision{UserID: id, AI: configured.AI, Audio: configured.Audio}
		}
		accounts = append(accounts, Account{Decision: access, Admin: s.isAdmin(id), Listed: configured.Allowed})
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

// Suspend locks the account out and ends its sessions.
func (s *Service) Suspend(ctx context.Context, adminID, userID int64) error {
	return s.change(ctx, adminID, userID, ActionSuspend, func(a *Decision, now time.Time) { a.SuspendedAt = now })
}

func (s *Service) Restore(ctx context.Context, adminID, userID int64) error {
	return s.change(ctx, adminID, userID, ActionRestore, func(a *Decision, _ time.Time) { a.SuspendedAt = time.Time{} })
}

func (s *Service) SetAI(ctx context.Context, adminID, userID int64, on bool) error {
	action := ActionAIOff
	if on {
		action = ActionAIOn
	}
	return s.change(ctx, adminID, userID, action, func(a *Decision, _ time.Time) { a.AI = on })
}

func (s *Service) SetAudio(ctx context.Context, adminID, userID int64, on bool) error {
	action := ActionAudioOff
	if on {
		action = ActionAudioOn
	}
	return s.change(ctx, adminID, userID, action, func(a *Decision, _ time.Time) { a.Audio = on })
}

// SignOut ends the account's sessions and leaves its rights alone.
func (s *Service) SignOut(ctx context.Context, adminID, userID int64) error {
	if _, err := s.current(ctx, userID); err != nil {
		return err
	}
	event := Event{At: time.Now(), AdminID: adminID, Action: ActionSignOut, UserID: userID}
	if err := s.store.RecordSignOut(ctx, event); err != nil {
		return fmt.Errorf("sign out account: %w", err)
	}
	logChange(ctx, event)
	return nil
}

func (s *Service) change(ctx context.Context, adminID, userID int64, action Action, edit func(*Decision, time.Time)) error {
	access, err := s.current(ctx, userID)
	if err != nil {
		return err
	}
	now := time.Now()
	edit(&access, now)
	event := Event{At: now, AdminID: adminID, Action: action, UserID: userID}
	if err := s.store.PutAccountAccess(ctx, access, event, action == ActionSuspend); err != nil {
		return fmt.Errorf("change account access: %w", err)
	}
	logChange(ctx, event)
	return nil
}

func (s *Service) current(ctx context.Context, userID int64) (Decision, error) {
	if s.isAdmin(userID) {
		return Decision{}, ErrAdmin
	}
	if s.store == nil || userID < 0 {
		return Decision{}, ErrNotFound
	}
	access, ok, err := s.store.AccountAccess(ctx, userID)
	if err != nil {
		return Decision{}, fmt.Errorf("read account access: %w", err)
	}
	if ok {
		return access, nil
	}
	configured := s.configured(userID)
	if !configured.Allowed {
		return Decision{}, ErrNotFound
	}
	return Decision{UserID: userID, AI: configured.AI, Audio: configured.Audio}, nil
}

func (s *Service) Events(ctx context.Context, limit int) ([]Event, error) {
	if s.store == nil {
		return nil, nil
	}
	events, err := s.store.AccessEvents(ctx, limit)
	if err != nil {
		return nil, fmt.Errorf("list access events: %w", err)
	}
	return events, nil
}

func logChange(ctx context.Context, e Event) {
	slog.InfoContext(ctx, "account access changed", "action", e.Action, "admin_id", e.AdminID, "user_id", e.UserID)
}
