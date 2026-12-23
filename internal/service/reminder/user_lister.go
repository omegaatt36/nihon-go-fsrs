package reminder

import "context"

// UserLister enumerates the learners known to the system so the daily
// reminder can query due counts for each one.
type UserLister interface {
	KnownUsers(ctx context.Context) ([]int64, error)
}

// Allowlist says which accounts may use this server.
type Allowlist interface {
	Unrestricted() bool
	IsAuthorized(userID int64) bool
}

// AllowlistedUsers wraps a UserLister so only IDs admitted by the allowlist
// are returned. An unrestricted allowlist passes every known user through.
type AllowlistedUsers struct {
	inner     UserLister
	allowlist Allowlist
}

// NewAllowlistedUsers filters lister through allowlist.
func NewAllowlistedUsers(lister UserLister, allowlist Allowlist) *AllowlistedUsers {
	return &AllowlistedUsers{inner: lister, allowlist: allowlist}
}

func (a *AllowlistedUsers) KnownUsers(ctx context.Context) ([]int64, error) {
	users, err := a.inner.KnownUsers(ctx)
	if err != nil {
		return nil, err
	}
	if a.allowlist == nil || a.allowlist.Unrestricted() {
		return users, nil
	}
	out := make([]int64, 0, len(users))
	for _, id := range users {
		if a.allowlist.IsAuthorized(id) {
			out = append(out, id)
		}
	}
	return out, nil
}
