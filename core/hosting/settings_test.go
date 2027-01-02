package hosting

import (
	"flag"
	"io"
	"maps"
	"slices"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/ai"
)

func allSettings(c *Config) []Setting {
	return slices.Concat(
		c.Settings("127.0.0.1:7010", "app.db"), c.AgentSettings(), c.AISettings(ai.Explain, ai.RolePlay, "haiku"),
		[]Setting{c.AdminSetting(), c.ReminderSetting(), c.JoinRequestSetting()},
	)
}

func parse(t *testing.T, c *Config, args ...string) error {
	t.Helper()
	fs := flag.NewFlagSet("app", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := AddFlags(fs, allSettings(c)); err != nil {
		return err
	}
	return fs.Parse(args)
}

func TestAddFlags(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  map[string]string
		args []string
		want string
	}{
		{"default", nil, nil, "127.0.0.1:7010"},
		{"environment", map[string]string{"UI_LISTEN": ":8000"}, nil, ":8000"},
		{"empty variable", map[string]string{"UI_LISTEN": ""}, nil, "127.0.0.1:7010"},
		{"flag before the environment", map[string]string{"UI_LISTEN": ":8000"}, []string{"-ui-listen=:9000"}, ":9000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for name, value := range tt.env {
				t.Setenv(name, value)
			}
			var c Config
			if err := parse(t, &c, tt.args...); err != nil {
				t.Fatal(err)
			}
			if c.UIListen != tt.want || c.DBPath != "app.db" {
				t.Errorf("listens on %q with %q, want %q with app.db", c.UIListen, c.DBPath, tt.want)
			}
		})
	}
}

func TestAddFlagsReadsEveryKindOfValue(t *testing.T) {
	t.Setenv("LOCAL_USER_ID", "7")
	t.Setenv("MCP_ENABLED", "true")
	t.Setenv("GEMINI_DAILY_ROLE_PLAY", "3")
	t.Setenv("ALLOWED_TELEGRAM_IDS", "5,6")
	var c Config
	if err := parse(t, &c, "-admin-telegram-id=5", "-gemini-daily-haiku=2"); err != nil {
		t.Fatal(err)
	}
	if c.LocalUserID != 7 || !c.MCPEnabled || c.AllowedUserIDs != "5,6" || c.AdminUserID != "5" {
		t.Errorf("config = %+v", c)
	}
	want := map[ai.Feature]int{
		ai.Explain: ai.DefaultDailyLimit(ai.Explain), ai.RolePlay: 3, "haiku": 2,
		ai.Reading: 0, ai.Pronounce: 0, ai.Live: 0, ai.Mnemonic: 0, ai.Story: 0,
	}
	if got := c.aiLimits(); !maps.Equal(got, want) {
		t.Errorf("AI limits = %v, want %v", got, want)
	}
}

func TestAddFlagsRefusesAValueItCannotRead(t *testing.T) {
	t.Setenv("LOCAL_USER_ID", "me")
	if err := parse(t, &Config{}); err == nil {
		t.Error("an account ID that is no number was accepted")
	}
	if err := AddFlags(flag.NewFlagSet("app", flag.ContinueOnError), []Setting{{Name: "colour", Value: 3}}); err == nil {
		t.Error("a setting without a place for its value was accepted")
	}
}
