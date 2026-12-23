package main

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/urfave/cli/v3"

	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
)

// firstUserID is the account of a new server that names none: any positive ID
// works, and it matches the one the getting-started guide uses.
const firstUserID = 1

// signInCodeCommand signs in the first device of a server without Telegram,
// and is the way back in when no device is signed in any more. Whoever can run
// it can read the database anyway.
func signInCodeCommand() *cli.Command {
	var userID int64
	return &cli.Command{
		Name:  "sign-in-code",
		Usage: "print a one-time code that signs a browser in to this server, which may be running",
		Flags: []cli.Flag{
			&cli.Int64Flag{
				Name:        "user-id",
				Destination: &userID,
				Usage:       "account to sign in to (default: the admin, the local account, or the only account there is)",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			store, err := sqlite.Open(ctx, config.DBPath)
			if err != nil {
				return fmt.Errorf("open progress database %s: %w", config.DBPath, err)
			}
			defer store.Close()
			learners, err := store.KnownUsers(ctx)
			if err != nil {
				return fmt.Errorf("list learners: %w", err)
			}
			adminID, _ := webapp.ParseAdminUserID(adminUserID)
			allowlist := webapp.NewAllowlist(config.AllowedUserIDs)
			accounts, err := access.New(access.Options{Allowlist: allowlist, Store: store, AdminID: adminID})
			if err != nil {
				return err
			}
			allowed := func(id int64) bool { return accounts.Allowed(ctx, id) }
			account, err := signInAccount(userID, []int64{adminID, config.LocalUserID}, allowlist, allowed, learners)
			if err != nil {
				return err
			}
			code, err := otp.NewStore(store).Issue(ctx, account)
			if err != nil {
				return fmt.Errorf("issue sign-in code: %w", err)
			}
			_, err = fmt.Fprintf(cmd.Root().Writer, "Sign-in code for account %d: %s\nEnter it on the sign-in page within %d minutes. It works once.\n", account, code, int(otp.Lifetime.Minutes()))
			return err
		},
	}
}

// signInAccount picks the account a code is for: the requested one, else the
// first configured one, else the only one there is. It refuses to guess
// between several, and an account the server would turn away.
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
