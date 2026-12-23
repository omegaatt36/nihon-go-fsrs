package webapp

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/oidc/oidctest"
)

// oidcSite is the app and a provider, both running on this machine.
type oidcSite struct {
	h        *Handler
	provider *oidctest.Provider
	url      string
	server   *httptest.Server
}

func newOIDCSite(t *testing.T) *oidcSite {
	t.Helper()
	h, store := newTestHandlerWithStore(t)
	mux := http.NewServeMux()
	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)
	site := &oidcSite{h: h, provider: oidctest.New(t), url: server.URL, server: server}
	external, err := NewExternalSignIn(OIDCConfig{
		Issuer: site.provider.URL, ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret,
		Name: "Example", PublicURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.external, h.identities = external, store
	h.registerRoutes(mux)
	return site
}

// browser returns a client with its own cookies, signed in to userID unless
// it is zero.
func (s *oidcSite) browser(t *testing.T, userID int64) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	if userID != 0 {
		site, _ := url.Parse(s.url)
		jar.SetCookies(site, []*http.Cookie{{Name: sessionCookieName, Value: startSession(t, s.h.sessions, userID)}})
	}
	return &http.Client{
		Transport:     s.server.Client().Transport,
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// start asks for the provider's page.
func (s *oidcSite) start(t *testing.T, browser *http.Client, link bool) (status int, address string) {
	t.Helper()
	body, _ := json.Marshal(map[string]bool{"link": link})
	resp, err := browser.Post(s.url+"/ui/api/auth/oidc", "application/json", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var answer struct {
		URL string `json:"url"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&answer)
	return resp.StatusCode, answer.URL
}

// comeBack opens the address the provider sent browser to, and returns where
// the app sends it next.
func comeBack(t *testing.T, browser *http.Client, address string) string {
	t.Helper()
	resp, err := browser.Get(address)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("callback = %d, want a redirect", resp.StatusCode)
	}
	return resp.Header.Get("Location")
}

func (s *oidcSite) signIn(t *testing.T, browser *http.Client, link bool) string {
	t.Helper()
	status, address := s.start(t, browser, link)
	if status != http.StatusOK {
		t.Fatalf("start = %d", status)
	}
	return comeBack(t, browser, s.provider.SignIn(t, address))
}

// account is who browser is signed in to; zero for nobody.
func (s *oidcSite) account(t *testing.T, browser *http.Client) int64 {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
	site, _ := url.Parse(s.url)
	for _, cookie := range browser.Jar.Cookies(site) {
		req.AddCookie(cookie)
	}
	userID, _ := s.h.sessionUserID(req)
	return userID
}

func TestExternalSignInNeedsALinkFirst(t *testing.T) {
	s := newOIDCSite(t)
	laptop := s.browser(t, 0)
	if got := s.signIn(t, laptop, false); got != "/ui/?sign_in=unlinked" || s.account(t, laptop) != 0 {
		t.Fatalf("unlinked sign-in went to %q as %d, want it refused", got, s.account(t, laptop))
	}

	if got := s.signIn(t, s.browser(t, 42), true); got != "/ui/devices?link=linked" {
		t.Fatalf("linking went to %q", got)
	}
	if got := s.signIn(t, laptop, false); got != "/ui/" || s.account(t, laptop) != 42 {
		t.Fatalf("linked sign-in went to %q as %d, want /ui/ as 42", got, s.account(t, laptop))
	}

	if got := s.signIn(t, s.browser(t, 7), true); got != "/ui/devices?link=taken" {
		t.Errorf("another learner linking the same account went to %q", got)
	}

	phone := startSession(t, s.h.sessions, 42)
	_, view := devicesRequest(t, s.h, phone, nil)
	if view.Provider != "Example" || len(view.Identities) != 1 || view.Identities[0].Label != "learner@example.com" {
		t.Fatalf("devices = %+v, want the linked account", view)
	}
	_, view = devicesRequest(t, s.h, phone, url.Values{"action": {"unlink"}, "id": {"1"}})
	if len(view.Identities) != 0 {
		t.Errorf("identities after unlinking = %+v", view.Identities)
	}
	if got := s.signIn(t, s.browser(t, 0), false); got != "/ui/?sign_in=unlinked" {
		t.Errorf("sign-in after unlinking went to %q", got)
	}
}

func TestExternalSignInRespectsTheAllowlist(t *testing.T) {
	s := newOIDCSite(t)
	s.signIn(t, s.browser(t, 42), true)
	s.h.access = accessFor(t, NewAllowlist("7"))
	laptop := s.browser(t, 0)
	if got := s.signIn(t, laptop, false); got != "/ui/?sign_in=not_allowed" || s.account(t, laptop) != 0 {
		t.Errorf("sign-in went to %q as %d, want it refused", got, s.account(t, laptop))
	}
}

func TestExternalSignInOnlyFinishesWhereItStarted(t *testing.T) {
	s := newOIDCSite(t)
	s.signIn(t, s.browser(t, 42), true)

	starter, stranger := s.browser(t, 0), s.browser(t, 0)
	_, address := s.start(t, starter, false)
	back := s.provider.SignIn(t, address)
	if got := comeBack(t, stranger, back); got != "/ui/?sign_in=failed" || s.account(t, stranger) != 0 {
		t.Errorf("a browser that never asked went to %q as %d", got, s.account(t, stranger))
	}
	// The stranger started one too, so it holds an attempt, but not this one.
	s.start(t, stranger, false)
	if got := comeBack(t, stranger, back); got != "/ui/?sign_in=failed" || s.account(t, stranger) != 0 {
		t.Errorf("a browser with another attempt went to %q as %d", got, s.account(t, stranger))
	}
	if got := comeBack(t, starter, back); got != "/ui/" || s.account(t, starter) != 42 {
		t.Errorf("the browser that asked went to %q as %d", got, s.account(t, starter))
	}
	if got := comeBack(t, starter, back); got != "/ui/?sign_in=failed" {
		t.Errorf("the same answer worked twice: %q", got)
	}
}

func TestExternalSignInCancelledAtTheProvider(t *testing.T) {
	s := newOIDCSite(t)
	for link, want := range map[bool]string{false: "/ui/?sign_in=cancelled", true: "/ui/devices?link=cancelled"} {
		browser := s.browser(t, 42)
		_, address := s.start(t, browser, link)
		u, err := url.Parse(address)
		if err != nil {
			t.Fatal(err)
		}
		if got := comeBack(t, browser, s.url+oidcCallbackPath+"?"+url.Values{"error": {"access_denied"}, "state": {u.Query().Get("state")}}.Encode()); got != want {
			t.Errorf("link %v: went to %q, want %q", link, got, want)
		}
	}
}

func TestOnlyLearnersLinkExternalAccounts(t *testing.T) {
	s := newOIDCSite(t)
	for name, userID := range map[string]int64{"signed out": 0, "guest": -5} {
		if status, address := s.start(t, s.browser(t, userID), true); status != http.StatusForbidden || address != "" {
			t.Errorf("%s: start = %d %q, want 403", name, status, address)
		}
	}
}

func TestNewExternalSignInSettings(t *testing.T) {
	tests := []struct {
		name     string
		cfg      OIDCConfig
		wantName string
		wantErr  bool
	}{
		{name: "no client leaves it off", cfg: OIDCConfig{Issuer: googleIssuer}},
		{name: "Google", cfg: OIDCConfig{Issuer: googleIssuer, ClientID: "id", ClientSecret: "secret", PublicURL: "https://app.example/"}, wantName: "Google"},
		{name: "another provider", cfg: OIDCConfig{Issuer: "https://id.example/realm", ClientID: "id", ClientSecret: "secret", PublicURL: "https://app.example"}, wantName: "id.example"},
		{name: "named", cfg: OIDCConfig{Issuer: googleIssuer, ClientID: "id", ClientSecret: "secret", PublicURL: "https://app.example", Name: "Work"}, wantName: "Work"},
		{name: "no public URL", cfg: OIDCConfig{Issuer: googleIssuer, ClientID: "id", ClientSecret: "secret"}, wantErr: true},
		{name: "no secret", cfg: OIDCConfig{Issuer: googleIssuer, ClientID: "id", PublicURL: "https://app.example"}, wantErr: true},
		{name: "no client ID", cfg: OIDCConfig{Issuer: googleIssuer, ClientSecret: "secret", PublicURL: "https://app.example"}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NewExternalSignIn(tt.cfg)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewExternalSignIn() error = %v, want error %v", err, tt.wantErr)
			}
			if name := (&Handler{external: got}).externalSignInName(); name != tt.wantName {
				t.Errorf("name = %q, want %q", name, tt.wantName)
			}
		})
	}
}
