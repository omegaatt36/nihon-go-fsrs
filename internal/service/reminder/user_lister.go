package reminder

import "context"

// UserLister enumerates the learners known to the system so the daily
// reminder can query due counts for each one.
type UserLister interface {
	KnownUsers(ctx context.Context) ([]int64, error)
}

// Gate says which accounts may use this server.
type Gate interface {
	Allowed(ctx context.Context, userID int64) bool
}

// AllowedUsers wraps a UserLister so only accounts that may still use the
// server are returned.
type AllowedUsers struct {
	inner UserLister
	gate  Gate
}

// NewAllowedUsers filters lister through gate.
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
