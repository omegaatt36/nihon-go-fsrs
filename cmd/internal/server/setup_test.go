package server

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/jpquiz"
)

func TestSetupWiresEveryFeature(t *testing.T) {
	const (
		byBinary = "each binary sets it, or only the bot has it"
		byRun    = "Run sets it"
		byConfig = "empty unless configured"
		byPack   = "empty without a data or audio pack"
		other    = "belongs to an app for another language"
	)
	unset := map[string]string{
		"AdminReminderStatus": byRun, "AdminReminderTrigger": byRun, "Metrics": byRun, "Push": byRun,
		"BotSignIn": byBinary, "DevMode": byBinary,
		"ReminderSettings": byBinary, "Sessions": "the web app opens it over SessionRepo",
		"AdminUserID": byConfig, "AudioDir": byConfig, "BotToken": byConfig, "LocalUserID": byConfig, "Proxies": byConfig,
		"AudioPackAttribution": byPack, "AudioPackClips": byPack, "AudioPackFiles": byPack,
		"DataPackAttribution": byPack, "DataPackFiles": byPack,
		"AppName": other, "ChoiceDrills": other, "Mnemonics": "the Japanese word pages keep them", "SessionCookieName": other,
	}
	c := &Config{Config: hosting.Config{
		DBPath: filepath.Join(t.TempDir(), "progress.db"), GeminiAPIKey: "key", MCPEnabled: true,
		PublicURL: "https://nihongo.example.com", OIDCIssuer: "https://accounts.example.com", OIDCClientID: "id", OIDCClientSecret: "secret",
	}}
	setup, err := c.Setup(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer setup.Close()

	checkWired(t, setup.Params, unset)
	checkWired(t, japaneseOptions(&datapack.Loaded{Catalog: domain.DefaultCatalog()}, jpquiz.BuildQuizzes(domain.DefaultCatalog()), setup.Store), map[string]string{"ReadingSources": byPack})
}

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
