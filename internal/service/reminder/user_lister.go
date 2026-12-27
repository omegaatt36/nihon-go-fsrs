package reminder

import "context"

type UserLister interface {
	KnownUsers(ctx context.Context) ([]int64, error)
}

type Gate interface {
	Allowed(ctx context.Context, userID int64) bool
}

type AllowedUsers struct {
	inner UserLister
	gate  Gate
}

func NewAllowedUsers(lister UserLister, gate Gate) *AllowedUsers {
	return &AllowedUsers{inner: lister, gate: gate}
}

func (a *AllowedUsers) KnownUsers(ctx context.Context) ([]int64, error) {
	users, err := a.inner.KnownUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]int64, 0, len(users))
	for _, id := range users {
		if a.gate.Allowed(ctx, id) {
			out = append(out, id)
		}
	}
	return out, nil
}
