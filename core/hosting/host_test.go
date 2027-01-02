package hosting

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/drill"
	"github.com/omegaatt36/nihon-go-fsrs/core/language"
	"github.com/omegaatt36/nihon-go-fsrs/core/roleplay"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

func harborLanguage() language.Language {
	word := language.SampleWord{Text: "nave", Reading: "ˈnaːve"}
	return language.Language{
		Target: "it", Name: "Italian", LearnerLanguages: []string{"en"}, Reading: language.ReadingIPA, SpeechVoice: "it-IT",
		CourseSample: language.CourseSample{I: word, Student: word, Book: word, Water: word, IAmAStudent: "a", AreYouAStudent: "b", YesIAm: "c"},
		Tutor: map[string]language.Tutor{"en": {
			Explain: "x", Mnemonic: "x", ReadingTutor: "x", LiveCoach: "x", LiveReview: "x", RolePlay: "x",
			LiveMission: func(roleplay.Scenario) string { return "x" },
		}},
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

func TestRunServesAnAppWithItsMetrics(t *testing.T) {
	c := Config{UIListen: freeAddress(t), MetricsListen: freeAddress(t), DBPath: filepath.Join(t.TempDir(), "app.db"), LocalUserID: 5, ReminderEnabled: true, MCPEnabled: true}
	if err := c.KeepLocal(); err != nil {
		t.Fatal(err)
	}
	h, err := c.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	params := h.Params()
	params.AppName, params.Language, params.Drills = "Harbor", harborLanguage(), []study.ItemKind{drill.KindLessonWord}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.Run(ctx, params) }()
	for _, url := range []string{"http://" + c.UIListen + "/ui/health", "http://" + c.MetricsListen + "/metrics"} {
		var status int
		for range 100 {
			if res, err := http.Get(url); err == nil {
				status = res.StatusCode
				res.Body.Close()
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if status != http.StatusOK {
			t.Errorf("%s = %d, want 200", url, status)
		}
	}
	cancel()
	if err := <-done; err != nil {
		t.Errorf("stop: %v", err)
	}
}

func TestOpenRefusesBadSettings(t *testing.T) {
	for name, c := range map[string]Config{
		"local account off the allowlist": {LocalUserID: 5, AllowedUserIDs: "6"},
		"join requests without an admin":  {JoinRequests: true, AllowedUserIDs: "5"},
		"AI assistants at a bad address":  {MCPEnabled: true, PublicURL: "english.example.com"},
	} {
		t.Run(name, func(t *testing.T) {
			c.DBPath = ":memory:"
			if h, err := c.Open(t.Context()); err == nil {
				h.Close()
				t.Error("Open accepted it")
			}
		})
	}
}

func TestParamsFollowTheSettings(t *testing.T) {
	c := Config{DBPath: ":memory:", AllowedUserIDs: "5", AdminUserID: "5", GeminiAPIKey: "key", MCPEnabled: true, PublicURL: "https://harbor.example.com"}
	h, err := c.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	p := h.Params()
	if h.AdminID != 5 || p.AdminUserID != 5 || p.PublicURL != c.PublicURL || p.Access != h.Accounts || p.OTP != h.SignInOTP {
		t.Errorf("params do not carry the admin, the address, the accounts or the sign-in codes: %+v", p)
	}
	if p.AI == nil || p.AccessTokens == nil || p.OAuth == nil {
		t.Error("a feature the settings turned on is off")
	}
	if p.Mnemonics != nil || p.Mistakes != nil {
		t.Error("the app did not ask for memory aids or the mistakes notebook")
	}
}

func TestSignInCode(t *testing.T) {
	c := Config{DBPath: filepath.Join(t.TempDir(), "app.db"), AllowedUserIDs: "5"}
	var out bytes.Buffer
	if err := c.SignInCode(t.Context(), 0, &out); err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile(`account 5: (\S+)`).FindStringSubmatch(out.String())
	if code == nil || !strings.Contains(out.String(), "It works once") {
		t.Fatalf("output = %q, want a code for account 5", out.String())
	}
	h, err := c.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if account, ok, err := h.SignInOTP.Consume(t.Context(), code[1]); err != nil || !ok || account != 5 {
		t.Errorf("the code signs in account %d (%v, %v), want 5", account, ok, err)
	}
}
