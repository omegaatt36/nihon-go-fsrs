package hosting

import (
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func TestReminders(t *testing.T) {
	for _, tt := range []struct {
		name    string
		enabled bool
		admin   int64
	}{
		{"off", false, 5},
		{"without an admin", true, 0},
		{"with an admin", true, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := Config{DBPath: ":memory:", AllowedUserIDs: "5", ReminderEnabled: tt.enabled}
			if tt.admin != 0 {
				c.AdminUserID = "5"
			}
			h, err := c.Open(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer h.Close()
			params := h.Params()
			params.Language.LearnerLanguages = []string{"zh-TW"}
			deps, err := h.reminders(t.Context(), &params)
			if err != nil {
				t.Fatal(err)
			}
			if got := deps != nil; got != tt.enabled {
				t.Fatalf("reminders set up = %v, want %v", got, tt.enabled)
			}
			if got := params.Push != nil && params.ReminderSettings != nil; got != tt.enabled {
				t.Errorf("learners can set reminders = %v, want %v", got, tt.enabled)
			}
			if got, want := params.AdminReminderStatus != nil && params.AdminReminderTrigger != nil, tt.enabled && tt.admin != 0; got != want {
				t.Errorf("the admin sees reminders = %v, want %v", got, want)
			}
			if deps != nil {
				if message, ok := deps.Writer.WriteReminder(t.Context(), 7, map[study.ItemKind]int{"kana": 1}, time.Now()); !ok || !strings.Contains(message.Button, "開始練習") {
					t.Errorf("reminder = %+v, want it in the default language", message)
				}
			}
		})
	}
}

func TestPushContact(t *testing.T) {
	const project = "https://github.com/omegaatt36/nihon-go-fsrs"
	for url, want := range map[string]string{
		"": project, "http://localhost:7004": project, "https://english.example.com": "https://english.example.com",
	} {
		c := Config{PublicURL: url}
		if got := c.pushContact(); got != want {
			t.Errorf("pushContact() with %q = %q, want %q", url, got, want)
		}
	}
}
