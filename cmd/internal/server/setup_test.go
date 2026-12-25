package server

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webapp"
)

// A feature whose store or service is missing turns itself off without a word,
// so one forgotten in Setup would ship switched off with every other test
// passing. A new field of webapp.Params is either set by Setup or listed here.
func TestSetupWiresEveryFeature(t *testing.T) {
	const (
		byBinary = "each binary sets it, or only the bot has it"
		byConfig = "empty unless configured"
		byPack   = "empty without a data or audio pack"
		other    = "belongs to an app for another language"
	)
	unset := map[string]string{
		"Access": byBinary, "AdminReminderStatus": byBinary, "AdminReminderTrigger": byBinary, "AdminUserID": byBinary,
		"BotSignIn": byBinary, "DevMode": byBinary, "Metrics": byBinary, "OTP": byBinary, "Push": byBinary,
		"ReminderSettings": byBinary, "Sessions": "the web app opens it over SessionRepo",
		"AudioDir": byConfig, "BotToken": byConfig, "LocalUserID": byConfig, "Proxies": byConfig,
		"AudioPackAttribution": byPack, "AudioPackClips": byPack, "AudioPackFiles": byPack,
		"DataPackAttribution": byPack, "DataPackFiles": byPack, "ReadingSources": byPack,
		"ChoiceDrills": other, "Language": other, "SessionCookieName": other,
	}
	c := &Config{
		DBPath: filepath.Join(t.TempDir(), "progress.db"), GeminiAPIKey: "key", MCPEnabled: true,
		PublicURL: "https://nihongo.example.com", OIDCIssuer: "https://accounts.example.com", OIDCClientID: "id", OIDCClientSecret: "secret",
	}
	setup, err := c.Setup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Store.Close()

	params := reflect.ValueOf(setup.Params)
	for i := range params.NumField() {
		name := reflect.TypeFor[webapp.Params]().Field(i).Name
		reason, listed := unset[name]
		delete(unset, name)
		switch zero := params.Field(i).IsZero(); {
		case zero && !listed:
			t.Errorf("Setup leaves Params.%s empty, so what needs it is off; set it, or list it here with the reason", name)
		case !zero && listed:
			t.Errorf("Setup sets Params.%s, which is listed as unset (%s)", name, reason)
		}
	}
	for name := range unset {
		t.Errorf("Params has no field %s", name)
	}
}
