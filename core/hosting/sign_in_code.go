package hosting

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/omegaatt36/nihon-go-fsrs/core/access"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/core/webapp"
)

const firstUserID = 1

// SignInCode writes a one-time code that signs a browser in to userID, or with zero to the admin,
// the local account or the only account there is. The server may be running.
func (c *Config) SignInCode(ctx context.Context, userID int64, out io.Writer) error {
	store, err := c.openStore(ctx)
	if err != nil {
		return err
	}
	defer store.Close()
	learners, err := store.KnownUsers(ctx)
	if err != nil {
		return fmt.Errorf("list learners: %w", err)
	}
	adminID, _ := webapp.ParseAdminUserID(c.AdminUserID)
	allowlist := webapp.NewAllowlist(c.AllowedUserIDs)
	accounts, err := access.New(access.Options{Allowlist: allowlist, Store: store, AdminID: adminID})
	if err != nil {
		return err
	}
	allowed := func(id int64) bool { return accounts.Allowed(ctx, id) }
	account, err := signInAccount(userID, []int64{adminID, c.LocalUserID}, allowlist, allowed, learners)
	if err != nil {
		return err
	}
	code, err := otp.NewStore(store).Issue(ctx, account)
	if err != nil {
		return fmt.Errorf("issue sign-in code: %w", err)
	}
	_, err = fmt.Fprintf(out, "Sign-in code for account %d: %s\nEnter it on the sign-in page within %d minutes. It works once.\n", account, code, int(otp.Lifetime.Minutes()))
	return err
}

func signInAccount(requested int64, configured []int64, allowlist *webapp.Allowlist, allowed func(int64) bool, learners []int64) (int64, error) {
	if requested != 0 {
		configured = []int64{requested}
	}
	if i := slices.IndexFunc(configured, func(id int64) bool { return id != 0 }); i >= 0 {
		account := configured[i]
		if account < 0 || !allowed(account) {
			return 0, fmt.Errorf("account %d may not sign in: it must be positive, on the allowlist or approved, and not suspended", account)
		}
		return account, nil
	}
	candidates := allowlist.IDs()
	if allowlist.Unrestricted() {
		candidates = learners
	}
	switch len(candidates) {
	case 0:
		return firstUserID, nil
	case 1:
		return candidates[0], nil
	default:
		return 0, errors.New("this server has several accounts: choose one with --user-id")
	}
}
