package webapp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/oidc/oidctest"
	"github.com/omegaatt36/nihon-go-fsrs/core/otp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/access"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/oauth"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
	"github.com/omegaatt36/nihon-go-fsrs/internal/testutil"
)

const (
	testAdminID  = 1
	testMemberID = 2
)

// accessFor is the gate of a server that only has an allowlist.
func accessFor(t *testing.T, allowlist *Allowlist) *access.Service {
	t.Helper()
	service, err := access.New(access.Options{Allowlist: allowlist})
	if err != nil {
		t.Fatal(err)
	}
	return service
}

// joinSite is a server for accounts 1, the admin, and 2 that takes join
// requests, behind the middleware it ships with.
type joinSite struct {
	*oidcSite
	store *sqlite.Store
}

func newJoinSite(t *testing.T) *joinSite {
	t.Helper()
	store, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	audio := t.TempDir()
	if err := os.WriteFile(filepath.Join(audio, "abc.mp3"), []byte("clip"), 0o644); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(nil)
	server.StartTLS()
	t.Cleanup(server.Close)
	provider := oidctest.New(t)
	external, err := NewExternalSignIn(OIDCConfig{
		Issuer: provider.URL, ClientID: oidctest.ClientID, ClientSecret: oidctest.ClientSecret, Name: "Example", PublicURL: server.URL,
	})
	if err != nil {
		t.Fatal(err)
	}
	allowlist := NewAllowlist(fmt.Sprintf("%d,%d", testAdminID, testMemberID))
	accounts, err := access.New(access.Options{Allowlist: allowlist, Store: store, AdminID: testAdminID, Requests: true})
	if err != nil {
		t.Fatal(err)
	}
	tokens, err := accesstoken.New(store)
	if err != nil {
		t.Fatal(err)
	}
	oauthService, err := oauth.New(store, tokens, server.URL+mcpPath)
	if err != nil {
		t.Fatal(err)
	}
	sessions := NewSessionStore(store)
	t.Cleanup(sessions.Close)
	quizzes := practice.BuildQuizzes(testutil.Catalog())
	h, err := newJapaneseHandler(quizzes, Params{
		Scheduler: practice.NewScheduler(store), Catalog: testutil.Catalog(),
		Allowlist: allowlist, Access: accounts, AdminUserID: testAdminID,
		External: external, Identities: store, OTP: otp.NewStore(store), Sessions: sessions,
		Courses: store, Corrections: store, CardSuggestions: store, LessonChecks: store, Milestones: store,
		Mistakes: store, LearnerPreferences: store, LiveSessions: store, LiveReviews: store, WordMnemonics: store,
		AudioDir: audio, AI: testAI(t, newFakeGemini(t, http.StatusOK, `{}`), store, nil),
		AccessTokens: tokens, OAuth: oauthService, PublicURL: server.URL,
		DataPackFiles: []string{"words.json", "grammar/secret-book-1.json", "grammar/secret-book-2.json"},
	})
	if err != nil {
		t.Fatal(err)
	}
	server.Config.Handler = h.serve(nil)
	return &joinSite{oidcSite: &oidcSite{h: h, provider: provider, url: server.URL, server: server}, store: store}
}

// comeAs makes the provider sign in another person from now on.
func (s *joinSite) comeAs(subject, email string) {
	s.provider.Subject, s.provider.Email = subject, email
}

// ask goes to the provider to ask to join.
func (s *joinSite) ask(t *testing.T, browser *http.Client) string {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+"/ui/api/auth/oidc", strings.NewReader(`{"join":true}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(timezoneHeader, "America/New_York")
	resp, err := browser.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var answer struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&answer); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("start = %d, %v", resp.StatusCode, err)
	}
	return comeBack(t, browser, s.provider.SignIn(t, answer.URL))
}

func (s *joinSite) status(t *testing.T, browser *http.Client, path string) int {
	t.Helper()
	resp, err := browser.Get(s.url + path)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// admin loads the admin page, or posts form to it, as browser.
func (s *joinSite) admin(t *testing.T, browser *http.Client, form url.Values) (int, adminView) {
	t.Helper()
	var resp *http.Response
	var err error
	if form == nil {
		resp, err = browser.Get(s.url + "/ui/api/admin")
	} else {
		resp, err = browser.PostForm(s.url+"/ui/api/admin/access", form)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var envelope struct {
		Data adminView `json:"data"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&envelope)
	return resp.StatusCode, envelope.Data
}

func (s *joinSite) act(t *testing.T, admin *http.Client, action, field, target string) adminView {
	t.Helper()
	status, view := s.admin(t, admin, url.Values{"action": {action}, field: {target}})
	if status != http.StatusOK {
		t.Fatalf("%s %s = %d %q", action, target, status, view.AccessError)
	}
	return view
}

func (v adminView) account(t *testing.T, id string) adminAccountView {
	t.Helper()
	i := slices.IndexFunc(v.Accounts, func(a adminAccountView) bool { return a.ID == id })
	if i < 0 {
		t.Fatalf("no account %s in %+v", id, v.Accounts)
	}
	return v.Accounts[i]
}

// approvedID is the only account that came from a request.
func (v adminView) approvedID(t *testing.T) string {
	t.Helper()
	i := slices.IndexFunc(v.Accounts, func(a adminAccountView) bool { return !a.Listed })
	if i < 0 {
		t.Fatalf("no approved account in %+v", v.Accounts)
	}
	return v.Accounts[i].ID
}

func TestJoinRequestIsAnsweredByTheAdmin(t *testing.T) {
	s := newJoinSite(t)
	admin, visitor := s.browser(t, testAdminID), s.browser(t, 0)

	// Signing in alone asks for nothing.
	if got := s.signIn(t, visitor, false); got != "/ui/?sign_in=unlinked" {
		t.Fatalf("sign-in went to %q", got)
	}
	if _, view := s.admin(t, admin, nil); !view.RequestsOpen || len(view.Requests) != 0 {
		t.Fatalf("requests before anyone asked = %+v", view.Requests)
	}

	if got := s.ask(t, visitor); got != "/ui/?sign_in=requested" {
		t.Fatalf("asking went to %q", got)
	}
	for _, again := range []func() string{func() string { return s.ask(t, visitor) }, func() string { return s.signIn(t, visitor, false) }} {
		if got := again(); got != "/ui/?sign_in=pending" {
			t.Fatalf("coming back went to %q, want pending", got)
		}
	}
	site, _ := url.Parse(s.url)
	if cookies := visitor.Jar.Cookies(site); len(cookies) != 0 {
		t.Errorf("a pending visitor holds cookies %v", cookies)
	}

	_, view := s.admin(t, admin, nil)
	if len(view.Requests) != 1 || view.Requests[0].Email != "learner@example.com" || view.Requests[0].EmailVerified {
		t.Fatalf("requests = %+v, want the one visitor with an unverified address", view.Requests)
	}
	view = s.act(t, admin, "approve", "id", strconv.FormatInt(view.Requests[0].ID, 10))
	if len(view.Requests) != 0 || len(view.Events) != 1 || view.Events[0].Action != domain.AccessApprove || view.Events[0].Label != "learner@example.com" {
		t.Fatalf("after approval requests = %+v, events = %+v", view.Requests, view.Events)
	}
	id := view.approvedID(t)
	if a := view.account(t, id); a.AI || a.Audio || a.Suspended || a.Labels[0] != "learner@example.com" {
		t.Errorf("new account = %+v, want neither AI nor audio", a)
	}

	if s.status(t, visitor, "/ui/api/home") != http.StatusUnauthorized {
		t.Error("approval signed a browser in by itself")
	}
	if got := s.signIn(t, visitor, false); got != "/ui/" {
		t.Fatalf("sign-in after approval went to %q", got)
	}
	account := s.account(t, visitor)
	if strconv.FormatInt(account, 10) != id || account < 1<<52 || account >= 1<<53 {
		t.Errorf("signed in as %d, want %s, above every Telegram ID and exact in JavaScript", account, id)
	}
	if got := s.status(t, visitor, "/ui/api/home"); got != http.StatusOK {
		t.Errorf("home of the new account = %d", got)
	}
}

func TestApprovedAccountKeepsTheBrowsersTimezone(t *testing.T) {
	s := newJoinSite(t)
	admin, visitor := s.browser(t, testAdminID), s.browser(t, 0)
	s.ask(t, visitor)
	s.act(t, admin, "approve", "id", "1")
	s.ask(t, visitor)
	plan, ok, err := s.h.scheduler.DailyPlan(t.Context(), s.account(t, visitor), time.Now())
	if err != nil || !ok || plan.Timezone != "America/New_York" {
		t.Errorf("daily plan = %+v, %v, %v, want the browser's zone", plan, ok, err)
	}
}

func TestDeclinedVisitorCannotAskAgain(t *testing.T) {
	s := newJoinSite(t)
	admin, visitor := s.browser(t, testAdminID), s.browser(t, 0)
	s.ask(t, visitor)
	view := s.act(t, admin, "decline", "id", "1")
	if len(view.Requests) != 0 || view.Events[0].Action != domain.AccessDecline || view.Events[0].UserID != "" {
		t.Fatalf("after declining = %+v", view)
	}
	for range 2 {
		if got := s.ask(t, visitor); got != "/ui/?sign_in=declined" {
			t.Fatalf("asking again went to %q", got)
		}
	}
	if _, view := s.admin(t, admin, nil); len(view.Requests) != 0 {
		t.Errorf("a declined visitor is waiting again: %+v", view.Requests)
	}
	if status, _ := s.admin(t, admin, url.Values{"action": {"approve"}, "id": {"1"}}); status != http.StatusNotFound {
		t.Errorf("approving a declined request = %d, want 404", status)
	}
}

func TestJoinRequestsAreLimited(t *testing.T) {
	t.Run("per client", func(t *testing.T) {
		s := newJoinSite(t)
		for i := range joinsPerWindow + 1 {
			s.comeAs(fmt.Sprintf("subject-%d", i), "")
			want := "/ui/?sign_in=requested"
			if i == joinsPerWindow {
				want = "/ui/?sign_in=busy"
			}
			if got := s.ask(t, s.browser(t, 0)); got != want {
				t.Fatalf("request %d went to %q, want %q", i+1, got, want)
			}
		}
	})
	t.Run("waiting", func(t *testing.T) {
		s := newJoinSite(t)
		for i := range access.MaxPending {
			if state, err := s.h.access.Request(t.Context(), domain.JoinRequest{Issuer: "i", Subject: strconv.Itoa(i)}); err != nil || state != access.RequestSent {
				t.Fatalf("request %d = %v, %v", i, state, err)
			}
		}
		if got := s.ask(t, s.browser(t, 0)); got != "/ui/?sign_in=busy" {
			t.Errorf("request over the cap went to %q", got)
		}
	})
}

// Without the setting, an upgraded server behaves as before.
func TestJoinRequestsAreOffByDefault(t *testing.T) {
	s := newOIDCSite(t)
	s.h.access = accessFor(t, NewAllowlist("42"))
	resp, err := s.browser(t, 0).Post(s.url+"/ui/api/auth/oidc", "application/json", strings.NewReader(`{"join":true}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("asking to join = %d, want 403", resp.StatusCode)
	}
	if got := s.signIn(t, s.browser(t, 0), false); got != "/ui/?sign_in=unlinked" {
		t.Errorf("sign-in went to %q", got)
	}
}

func TestSuspensionEndsEverythingAtOnce(t *testing.T) {
	s := newJoinSite(t)
	admin, member := s.browser(t, testAdminID), s.browser(t, testMemberID)
	s.signIn(t, member, true)
	code, err := s.h.otp.Issue(t.Context(), testMemberID)
	if err != nil {
		t.Fatal(err)
	}
	token, err := s.h.accessTokens.Issue(t.Context(), accesstoken.IssueRequest{UserID: testMemberID, Name: "mine", Scope: domain.ScopeProgressRead}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mcp := func() int {
		status, _ := callTool(t, s.server.Config.Handler, token.Secret, "get_today", `{}`)
		return status
	}
	if s.status(t, member, "/ui/api/home") != http.StatusOK || mcp() != http.StatusOK {
		t.Fatal("the member should start out signed in")
	}

	if view := s.act(t, admin, "suspend", "user_id", "2"); !view.account(t, "2").Suspended || view.account(t, "2").Devices != 0 {
		t.Fatalf("after suspension = %+v", view.account(t, "2"))
	}
	if got := s.status(t, member, "/ui/api/home"); got != http.StatusUnauthorized {
		t.Errorf("home = %d, want 401", got)
	}
	if got := s.status(t, member, "/ui/static/audio/abc.mp3"); got != http.StatusUnauthorized {
		t.Errorf("audio = %d, want 401", got)
	}
	if got := mcp(); got != http.StatusUnauthorized {
		t.Errorf("AI assistant = %d, want 401", got)
	}
	if got := s.signIn(t, member, false); got != "/ui/?sign_in=not_allowed" {
		t.Errorf("signing in again went to %q", got)
	}
	if err := s.h.issueSessionCookie(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/", nil), testMemberID, "", deviceSession); err == nil {
		t.Error("a suspended account was given a session")
	}

	s.act(t, admin, "restore", "user_id", "2")
	if got := s.status(t, member, "/ui/api/home"); got != http.StatusUnauthorized {
		t.Errorf("restoring revived an old session: %d", got)
	}
	if got := mcp(); got != http.StatusUnauthorized {
		t.Errorf("restoring revived an old token: %d", got)
	}
	if _, ok, _ := s.h.otp.Consume(t.Context(), code); ok {
		t.Error("restoring revived an old sign-in code")
	}
	if got := s.signIn(t, member, false); got != "/ui/" {
		t.Errorf("signing in after restoring went to %q", got)
	}
}

func TestAccountRightsGateAIAndAudio(t *testing.T) {
	s := newJoinSite(t)
	admin, visitor := s.browser(t, testAdminID), s.browser(t, 0)
	s.ask(t, visitor)
	id := s.act(t, admin, "approve", "id", "1").approvedID(t)
	s.signIn(t, visitor, false)

	check := func(browser *http.Client, wantAudio, wantAI int) {
		t.Helper()
		if got := s.status(t, browser, "/ui/static/audio/abc.mp3"); got != wantAudio {
			t.Errorf("audio = %d, want %d", got, wantAudio)
		}
		if got := s.status(t, browser, "/ui/api/live"); got != wantAI {
			t.Errorf("AI = %d, want %d", got, wantAI)
		}
	}
	check(visitor, http.StatusForbidden, http.StatusForbidden)
	s.act(t, admin, "audio_on", "user_id", id)
	check(visitor, http.StatusOK, http.StatusForbidden)
	s.act(t, admin, "ai_on", "user_id", id)
	check(visitor, http.StatusOK, http.StatusOK)
	s.act(t, admin, "ai_off", "user_id", id)
	s.act(t, admin, "audio_off", "user_id", id)
	check(visitor, http.StatusForbidden, http.StatusForbidden)

	member := s.browser(t, testMemberID)
	check(member, http.StatusOK, http.StatusOK)
	s.act(t, admin, "ai_off", "user_id", "2")
	check(member, http.StatusOK, http.StatusForbidden)
}

func TestAdminActionsAreTheAdminsAlone(t *testing.T) {
	s := newJoinSite(t)
	s.ask(t, s.browser(t, 0))
	form := url.Values{"action": {"approve"}, "id": {"1"}}
	for name, browser := range map[string]*http.Client{"visitor": s.browser(t, 0), "member": s.browser(t, testMemberID)} {
		if status, view := s.admin(t, browser, form); status != http.StatusForbidden || len(view.Accounts) != 0 {
			t.Errorf("%s approving = %d %+v, want 403", name, status, view)
		}
		if status, view := s.admin(t, browser, nil); status != http.StatusForbidden || len(view.Accounts) != 0 {
			t.Errorf("%s reading the admin page = %d, want 403", name, status)
		}
	}

	admin := s.browser(t, testAdminID)
	req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+"/ui/api/admin/access", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Sec-Fetch-Site", "same-site")
	resp, err := admin.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("another site approving through the admin's browser = %d, want 403", resp.StatusCode)
	}
	// Parameters in the address would end up in proxy logs and links.
	if resp, err := admin.Post(s.url+"/ui/api/admin/access?"+form.Encode(), "application/x-www-form-urlencoded", nil); err != nil || resp.StatusCode != http.StatusBadRequest {
		t.Errorf("approving through the address = %v, %v, want 400", resp.StatusCode, err)
	}

	for _, tt := range []struct {
		name string
		form url.Values
		want int
	}{
		{"suspend the admin", url.Values{"action": {"suspend"}, "user_id": {"1"}}, http.StatusForbidden},
		{"sign the admin out", url.Values{"action": {"sign_out"}, "user_id": {"1"}}, http.StatusForbidden},
		{"an account that does not exist", url.Values{"action": {"ai_on"}, "user_id": {"99"}}, http.StatusNotFound},
		{"a guest", url.Values{"action": {"suspend"}, "user_id": {"-5"}}, http.StatusNotFound},
		{"unknown action", url.Values{"action": {"promote"}, "user_id": {"2"}}, http.StatusBadRequest},
		{"no account", url.Values{"action": {"suspend"}}, http.StatusBadRequest},
	} {
		if status, _ := s.admin(t, admin, tt.form); status != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, status, tt.want)
		}
	}
	if _, view := s.admin(t, admin, nil); len(view.Requests) != 1 || len(view.Events) != 0 {
		t.Errorf("a refused action left a trace: %+v", view)
	}
}

func TestSignOutLeavesTheAccountOpen(t *testing.T) {
	s := newJoinSite(t)
	admin, member := s.browser(t, testAdminID), s.browser(t, testMemberID)
	s.signIn(t, member, true)
	s.act(t, admin, "sign_out", "user_id", "2")
	if got := s.status(t, member, "/ui/api/home"); got != http.StatusUnauthorized {
		t.Errorf("home = %d, want 401", got)
	}
	if got := s.signIn(t, member, false); got != "/ui/" {
		t.Errorf("signing in again went to %q", got)
	}
}

// routeList collects the patterns registered on it.
type routeList struct{ patterns []string }

func (l *routeList) Handle(pattern string, _ http.Handler) { l.patterns = append(l.patterns, pattern) }

func (l *routeList) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	l.patterns = append(l.patterns, pattern)
}

// Every route must either refuse someone without an account or be on the list
// of public ones, so that a new one cannot be left open by accident.
func TestOnlyListedRoutesAnswerWithoutAnAccount(t *testing.T) {
	public := []string{
		"GET /ui/", "GET /ui/health", "GET /ui/_app/", "GET /ui/icons/", "GET /ui/manifest.webmanifest", "GET /ui/service-worker.js",
		"GET /ui/api/bootstrap", "GET /ui/api/about", "GET /ui/api/", "POST /ui/api/",
		"POST /ui/api/auth", "POST /ui/api/auth/otp", "POST /ui/api/auth/sign-out", "POST /ui/api/auth/oidc", "GET /ui/auth/callback",
		"GET /oauth/authorize", "POST /oauth/authorize", "POST /oauth/token", "POST /oauth/revoke",
		"GET /.well-known/oauth-protected-resource", "GET /.well-known/oauth-protected-resource/mcp", "GET /.well-known/oauth-authorization-server",
	}
	s := newJoinSite(t)
	pending := s.browser(t, 0)
	s.ask(t, pending)
	var routes routeList
	s.h.registerRoutes(&routes)
	if len(routes.patterns) < 50 {
		t.Fatalf("only %d routes were listed", len(routes.patterns))
	}
	for _, pattern := range routes.patterns {
		if slices.Contains(public, pattern) {
			continue
		}
		method, path, ok := strings.Cut(pattern, " ")
		if !ok {
			method, path = http.MethodPost, pattern
		}
		req, _ := http.NewRequestWithContext(t.Context(), method, s.url+path, nil)
		resp, err := pending.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusUnauthorized && resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s answered a pending visitor with %d, want 401 or 403", pattern, resp.StatusCode)
		}
		// A handler that goes on after refusing sends its data behind the error.
		var refusal map[string]string
		plain := strings.TrimSpace(string(body)) == http.StatusText(http.StatusUnauthorized)
		if err := json.Unmarshal(body, &refusal); !plain && (err != nil || len(refusal) != 1 || refusal["error"] == "") {
			t.Errorf("%s answered a pending visitor with more than an error: %.200s", pattern, body)
		}
	}
}

func TestVisitorsDoNotSeeGrammarFileNames(t *testing.T) {
	s := newJoinSite(t)
	files := func(browser *http.Client) []string {
		resp, err := browser.Get(s.url + "/ui/api/about")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var envelope struct {
			Data aboutView `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Data.PackFiles
	}
	if got := files(s.browser(t, 0)); !slices.Equal(got, []string{"words.json", "grammar/*.json"}) {
		t.Errorf("a visitor sees %q", got)
	}
	if got := files(s.browser(t, testMemberID)); len(got) != 3 {
		t.Errorf("a member sees %q", got)
	}
}

func TestResponsesLimitFraming(t *testing.T) {
	s := newJoinSite(t)
	for path, want := range map[string]string{
		"/ui/":             "frame-ancestors 'self' https://*.telegram.org",
		"/ui/api/admin":    "frame-ancestors 'self' https://*.telegram.org",
		oauthAuthorizePath: "frame-ancestors 'none'",
	} {
		resp, err := s.browser(t, 0).Get(s.url + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if got := resp.Header.Get("Content-Security-Policy"); !strings.Contains(got, want) || resp.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: policy %q, want %q and nosniff", path, got, want)
		}
	}
}

// Log watchers such as CrowdSec parse these lines, and nothing in them may
// identify a person beyond the address.
func TestSecurityLog(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	s := newJoinSite(t)
	trusted, _ := ParseTrustedProxies("127.0.0.0/8,::1")
	s.h.proxies = Proxies{Trusted: trusted}
	post := func(browser *http.Client, path, body string, header ...string) {
		t.Helper()
		req, _ := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		for i := 0; i < len(header); i += 2 {
			req.Header.Set(header[i], header[i+1])
		}
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	visitor := s.browser(t, 0)
	for range codeTriesPerWindow + 1 {
		post(visitor, "/ui/api/auth/otp", `{"code":"SECRET-CODE"}`)
	}
	post(visitor, "/ui/api/auth", "", initDataHeader, "user=forged&hash=SECRET-HASH")
	post(s.browser(t, testMemberID), "/ui/api/admin/access", "")
	s.ask(t, visitor)

	type line struct{ Msg, Event, Reason, ClientIP string }
	var got []line
	for raw := range strings.Lines(logs.String()) {
		var fields map[string]any
		if err := json.Unmarshal([]byte(raw), &fields); err != nil {
			t.Fatal(err)
		}
		if fields["msg"] != securityMessage {
			continue
		}
		if len(fields) != 6 {
			t.Errorf("security line has other fields: %s", raw)
		}
		l := line{Event: fields["event"].(string), Reason: fields["reason"].(string), ClientIP: fields["client_ip"].(string)}
		if !slices.Contains(got, l) {
			got = append(got, l)
		}
	}
	want := []line{
		{Event: "sign_in_failed", Reason: "code", ClientIP: "203.0.113.7"},
		{Event: "rate_limited", Reason: "code", ClientIP: "203.0.113.7"},
		{Event: "sign_in_failed", Reason: "telegram", ClientIP: "203.0.113.7"},
		{Event: "admin_denied", Reason: "not_admin", ClientIP: "203.0.113.7"},
		{Event: "join", Reason: "requested", ClientIP: "127.0.0.1"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("security events = %+v\nwant %+v", got, want)
	}
	for _, secret := range []string{"SECRET", "learner@example.com"} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds %q", secret)
		}
	}
}

func TestJoinRequestSettings(t *testing.T) {
	store, err := sqlite.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	allowlist := NewAllowlist("1")
	accounts, err := access.New(access.Options{Allowlist: allowlist, Store: store, AdminID: 1, Requests: true})
	if err != nil {
		t.Fatal(err)
	}
	external, err := NewExternalSignIn(OIDCConfig{Issuer: googleIssuer, ClientID: "id", ClientSecret: "secret", PublicURL: "https://app.example"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name    string
		edit    func(*Params)
		wantErr bool
	}{
		{"complete", func(*Params) {}, false},
		{"no provider", func(p *Params) { p.External = nil }, true},
		{"everyone is one local account", func(p *Params) { p.LocalUserID = 1 }, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			params := Params{Allowlist: allowlist, Access: accounts, AdminUserID: 1, External: external, Sessions: NewSessionStore(newMemorySessionRepo())}
			t.Cleanup(params.Sessions.Close)
			tt.edit(&params)
			if _, err := newJapaneseHandler(practice.Quizzes{}, params); (err != nil) != tt.wantErr {
				t.Errorf("newHandler error = %v, want error %v", err, tt.wantErr)
			}
		})
	}
}
