package webapp

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Allowlist is the accounts that may sign in.
type Allowlist struct {
	ids          map[int64]struct{}
	unrestricted bool
}

// NewAllowlist reads account IDs separated by commas. An empty text lets everyone in.
func NewAllowlist(raw string) *Allowlist {
	raw = strings.TrimSpace(raw)
	a := &Allowlist{ids: make(map[int64]struct{})}
	if raw == "" {
		a.unrestricted = true
		return a
	}
	for part := range strings.SplitSeq(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			continue
		}
		a.ids[id] = struct{}{}
	}
	return a
}

func (a *Allowlist) IsAuthorized(userID int64) bool {
	if a == nil {
		return false
	}
	if a.unrestricted {
		return true
	}
	_, ok := a.ids[userID]
	return ok
}

// ValidateLocalUserID refuses an account for one-tap sign-in that is not allowed. Zero is none.
func (a *Allowlist) ValidateLocalUserID(userID int64) error {
	if userID < 0 || (userID > 0 && !a.IsAuthorized(userID)) {
		return fmt.Errorf("local user ID must be positive and allowed")
	}
	return nil
}

// Unrestricted reports whether everyone may sign in.
func (a *Allowlist) Unrestricted() bool {
	return a != nil && a.unrestricted
}

func (a *Allowlist) IDs() []int64 {
	if a == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(a.ids))
}

func (a *Allowlist) Size() int {
	if a == nil {
		return 0
	}
	return len(a.ids)
}
