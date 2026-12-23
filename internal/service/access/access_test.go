package access

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// stubAllowlist lists the accounts the settings let in; nil lets in everyone.
type stubAllowlist []int64

func (a stubAllowlist) IsAuthorized(userID int64) bool { return a == nil || slices.Contains(a, userID) }
func (a stubAllowlist) Unrestricted() bool             { return a == nil }
func (a stubAllowlist) IDs() []int64                   { return a }

// stubStore answers lookups with preset accounts. Its embedded Store is nil,
// so a test that reaches anything else fails loudly.
type stubStore struct {
	Store
	accounts map[int64]domain.AccountAccess
	learners []int64
	err      error
}

func (s stubStore) AccountAccess(_ context.Context, userID int64) (domain.AccountAccess, bool, error) {
	a, ok := s.accounts[userID]
	return a, ok, s.err
}

func (s stubStore) AccountAccesses(context.Context) ([]domain.AccountAccess, error) {
	var all []domain.AccountAccess
	for _, a := range s.accounts {
		all = append(all, a)
	}
	return all, s.err
}

func (s stubStore) KnownUsers(context.Context) ([]int64, error) { return s.learners, s.err }

func TestRights(t *testing.T) {
	const admin = 1
	now := time.Now()
	decided := map[int64]domain.AccountAccess{
		admin: {UserID: admin, SuspendedAt: now},
		3:     {UserID: 3, AI: false, Audio: true},
		4:     {UserID: 4, SuspendedAt: now, AI: true, Audio: true},
		50:    {UserID: 50, ApprovedAt: now},
		51:    {UserID: 51, ApprovedAt: now, AI: true, Audio: true},
		52:    {UserID: 52, ApprovedAt: now, SuspendedAt: now, AI: true, Audio: true},
		60:    {UserID: 60, AI: true, Audio: true},
	}
	all := Rights{Allowed: true, AI: true, Audio: true}
	listed := stubAllowlist{admin, 2, 3, 4}
	tests := []struct {
		name      string
		allowlist stubAllowlist
		userID    int64
		err       error
		want      Rights
	}{
		{name: "allowlisted account the admin never touched", allowlist: listed, userID: 2, want: all},
		{name: "allowlisted account limited by the admin", allowlist: listed, userID: 3, want: Rights{Allowed: true, Audio: true}},
		{name: "suspension wins over the allowlist", allowlist: listed, userID: 4},
		{name: "approved account starts with nothing extra", allowlist: listed, userID: 50, want: Rights{Allowed: true}},
		{name: "approved account given AI and audio", allowlist: listed, userID: 51, want: all},
		{name: "approved account suspended", allowlist: listed, userID: 52},
		{name: "account taken off the allowlist", allowlist: listed, userID: 60},
		{name: "stranger", allowlist: listed, userID: 99},
		{name: "guest", allowlist: listed, userID: -5},
		{name: "the settings alone decide about the admin", allowlist: listed, userID: admin, want: all},
		{name: "a storage failure refuses", allowlist: listed, userID: 2, err: errors.New("disk")},

		{name: "open server keeps AI from others", userID: 99, want: Rights{Allowed: true, Audio: true}},
		{name: "open server gives the admin AI", userID: admin, want: all},
		{name: "open server lets guests in", userID: -5, want: Rights{Allowed: true, Audio: true}},
		{name: "suspension works on an open server", userID: 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			service, err := New(Options{Allowlist: tt.allowlist, Store: stubStore{accounts: decided, err: tt.err}, AdminID: admin})
			if err != nil {
				t.Fatal(err)
			}
			if got := service.Rights(t.Context(), tt.userID); got != tt.want {
				t.Errorf("Rights(%d) = %+v, want %+v", tt.userID, got, tt.want)
			}
		})
	}
}

func TestAccountsListsWhoMayUseTheServer(t *testing.T) {
	now := time.Now()
	service, err := New(Options{Allowlist: stubAllowlist{2, 7}, AdminID: 7, Store: stubStore{
		learners: []int64{-5, 2, 99},
		accounts: map[int64]domain.AccountAccess{50: {UserID: 50, ApprovedAt: now}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	accounts, err := service.Accounts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for _, a := range accounts {
		ids = append(ids, a.UserID)
	}
	if !slices.Equal(ids, []int64{7, 2, 50}) || !accounts[0].Admin || !accounts[1].Listed || accounts[2].Listed {
		t.Errorf("accounts = %+v, want the admin, the listed one and the approved one", accounts)
	}
}

func TestNewRefusesUnsafeJoinRequests(t *testing.T) {
	tests := []struct {
		name    string
		options Options
		wantErr string
	}{
		{"complete", Options{Allowlist: stubAllowlist{1}, Store: stubStore{}, AdminID: 1}, ""},
		{"everyone may sign in already", Options{Allowlist: stubAllowlist(nil), Store: stubStore{}, AdminID: 1}, "ALLOWED_USER_IDS"},
		{"no admin", Options{Allowlist: stubAllowlist{1}, Store: stubStore{}}, "ADMIN_USER_ID"},
		{"admin cannot sign in", Options{Allowlist: stubAllowlist{2}, Store: stubStore{}, AdminID: 1}, "ADMIN_USER_ID"},
		{"nowhere to keep them", Options{Allowlist: stubAllowlist{1}, AdminID: 1}, "store"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := New(tt.options); err != nil {
				t.Errorf("without requests: %v", err)
			}
			tt.options.Requests = true
			_, err := New(tt.options)
			if tt.wantErr == "" && err != nil || tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("New() = %v, want an error naming %q", err, tt.wantErr)
			}
		})
	}
}

func TestNewUserIDAvoidsTelegram(t *testing.T) {
	seen := map[int64]bool{}
	for range 1000 {
		id, err := newUserID()
		if err != nil {
			t.Fatal(err)
		}
		if id < 1<<52 || id >= 1<<53 || seen[id] {
			t.Fatalf("newUserID() = %d, want a new one of 53 bits", id)
		}
		seen[id] = true
	}
}

func TestCleanEmail(t *testing.T) {
	for raw, want := range map[string]string{
		"learner@example.com":              "learner@example.com",
		"學習者@例え.jp":                        "學習者@例え.jp",
		"a@b.c\n\u202eadmin\u200b@x.y\x00": "a@b.cadmin@x.y",
	} {
		if got := cleanEmail(raw); got != want {
			t.Errorf("cleanEmail(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := cleanEmail(strings.Repeat("a", 1000)); len(got) != maxEmailLength {
		t.Errorf("a long address keeps %d characters", len(got))
	}
}
