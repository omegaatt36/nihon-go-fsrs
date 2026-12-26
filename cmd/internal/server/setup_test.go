package server

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// A feature whose store or service is missing turns itself off without a word,
// so one forgotten in Setup would ship switched off with every other test
// passing. A new field of webapp.Params or japanese.Options is either set by Setup or listed here.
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
		"DataPackAttribution": byPack, "DataPackFiles": byPack,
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

	checkWired(t, setup.Params, unset)
	checkWired(t, japaneseOptions(&datapack.Loaded{}, practice.BuildQuizzes(domain.DefaultCatalog()), setup.Store), map[string]string{"ReadingSources": byPack})
}

// checkWired fails for each empty field of params that unset does not list,
// and for each it lists wrongly.
func checkWired(t *testing.T, params any, unset map[string]string) {
	t.Helper()
	v := reflect.ValueOf(params)
	for i := range v.NumField() {
		name := v.Type().Field(i).Name
		reason, listed := unset[name]
		delete(unset, name)
		switch zero := v.Field(i).IsZero(); {
		case zero && !listed:
			t.Errorf("Setup leaves %T.%s empty, so what needs it is off; set it, or list it here with the reason", params, name)
		case !zero && listed:
			t.Errorf("Setup sets %T.%s, which is listed as unset (%s)", params, name, reason)
		}
	}
	for name := range unset {
		t.Errorf("%T has no field %s", params, name)
	}
}
