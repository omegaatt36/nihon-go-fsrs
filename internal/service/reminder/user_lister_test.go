package reminder

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type fakeUserLister struct {
	users []int64
	err   error
}

func (f *fakeUserLister) KnownUsers(context.Context) ([]int64, error) {
	return f.users, f.err
}

// stubGate admits the accounts it lists.
type stubGate []int64

func (g stubGate) Allowed(_ context.Context, userID int64) bool { return slices.Contains(g, userID) }

func TestAllowedUsersLeavesOutAccountsShutOut(t *testing.T) {
	lister := NewAllowedUsers(&fakeUserLister{users: []int64{1, 2, 3}}, stubGate{2, 3})
	got, err := lister.KnownUsers(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []int64{2, 3}) {
		t.Fatalf("KnownUsers = %v, want [2 3]", got)
	}
}

func TestAllowedUsersPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	lister := NewAllowedUsers(&fakeUserLister{err: wantErr}, stubGate{1})
	if _, err := lister.KnownUsers(t.Context()); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
