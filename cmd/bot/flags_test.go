package main

import (
	"context"
	"testing"

	"github.com/urfave/cli/v3"
)

func TestAccountSettingsKeepTheirTelegramNames(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		args []string
	}{
		{name: "environment", env: map[string]string{"ALLOWED_USER_IDS": "5,6", "ADMIN_USER_ID": "5"}},
		{name: "older environment", env: map[string]string{"ALLOWED_TELEGRAM_IDS": "5,6", "ADMIN_TELEGRAM_ID": "5"}},
		{name: "both, the newer one wins", env: map[string]string{
			"ALLOWED_USER_IDS": "5,6", "ALLOWED_TELEGRAM_IDS": "7", "ADMIN_USER_ID": "5", "ADMIN_TELEGRAM_ID": "7",
		}},
		{name: "older flags", args: []string{"--allowed-telegram-ids=5,6", "--admin-telegram-id=5"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Cleanup(func() { config.AllowedUserIDs, config.AdminUserID = "", "" })
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			command := &cli.Command{Flags: flags(), Action: func(context.Context, *cli.Command) error { return nil }}
			if err := command.Run(t.Context(), append([]string{"bot"}, tt.args...)); err != nil {
				t.Fatal(err)
			}
			if config.AllowedUserIDs != "5,6" || config.AdminUserID != "5" {
				t.Errorf("allowed = %q, admin = %q, want 5,6 and 5", config.AllowedUserIDs, config.AdminUserID)
			}
		})
	}
}
