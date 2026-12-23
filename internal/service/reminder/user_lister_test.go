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

// allowlistStub admits the accounts it lists, or everyone when it is empty.
type allowlistStub []int64

func (a allowlistStub) Unrestricted() bool             { return len(a) == 0 }
func (a allowlistStub) IsAuthorized(userID int64) bool { return slices.Contains(a, userID) }

func TestAllowlistedUsersUnrestricted(t *testing.T) {
	lister := NewAllowlistedUsers(&fakeUserLister{users: []int64{1, 2}}, allowlistStub{})
	got, err := lister.KnownUsers(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("KnownUsers = %v, want [1 2]", got)
	}
}

func TestAllowlistedUsersFiltered(t *testing.T) {
	lister := NewAllowlistedUsers(&fakeUserLister{users: []int64{1, 2, 3}}, allowlistStub{2, 3})
	got, err := lister.KnownUsers(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("KnownUsers = %v, want [2 3]", got)
	}
}

func TestAllowlistedUsersPropagatesError(t *testing.T) {
	wantErr := errors.New("boom")
	lister := NewAllowlistedUsers(&fakeUserLister{err: wantErr}, allowlistStub{1})
	if _, err := lister.KnownUsers(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
