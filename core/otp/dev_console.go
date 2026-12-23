package otp

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// StartDevConsole issues a code and reads requests for replacement codes from stdin.
func StartDevConsole(ctx context.Context, store *Store, userID int64) error {
	return startDevConsole(ctx, store, userID, os.Stdin, os.Stderr)
}

func startDevConsole(ctx context.Context, store *Store, userID int64, input io.Reader, output io.Writer) error {
	issue := func() error {
		code, err := store.Issue(ctx, userID)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(output, "Dev login code (expires in 5 minutes): %s\nType otp and press Enter to issue a new code.\n", code)
		return err
	}
	if err := issue(); err != nil {
		return err
	}
	go func() {
		scanner := bufio.NewScanner(input)
		for scanner.Scan() {
			if strings.TrimSpace(scanner.Text()) == "otp" {
				if err := issue(); err != nil {
					fmt.Fprintf(output, "Could not issue dev login code: %v\n", err)
				}
			}
		}
	}()
	return nil
}
