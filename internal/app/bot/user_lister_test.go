package telegrambot

import (
	"context"
	"errors"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
)

type fakeUserLister struct {
	users []int64
	err   error
}

func (f *fakeUserLister) KnownUsers(context.Context) ([]int64, error) {
	return f.users, f.err
}

func TestAllowlistedUsersUnrestricted(t *testing.T) {
	lister := NewAllowlistedUsers(&fakeUserLister{users: []int64{1, 2}}, webapp.NewAllowlist(""))
	got, err := lister.KnownUsers(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != 1 || got[1] != 2 {
		t.Fatalf("KnownUsers = %v, want [1 2]", got)
	}
}

func TestAllowlistedUsersFiltered(t *testing.T) {
	lister := NewAllowlistedUsers(&fakeUserLister{users: []int64{1, 2, 3}}, webapp.NewAllowlist("2,3"))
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
	lister := NewAllowlistedUsers(&fakeUserLister{err: wantErr}, webapp.NewAllowlist("1"))
	if _, err := lister.KnownUsers(context.Background()); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
