package webapp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// The only test that drives the shipped handler chain over a real listener:
// middleware composition, cookie issuance and redemption, routing, scheduler,
// and the SQLite store in one pass. It talks to the JSON endpoints the SvelteKit
// client uses, and stays in-package so it can seed via the real store.
func TestServerEndToEndTelegramLoginToDueAnswer(t *testing.T) {
	ctx := context.Background()
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	const (
		botToken   = "e2e-bot-token"
		telegramID = int64(4242)
		nickname   = "e2e"
		seededKana = "あ"
	)
	if err := store.Upsert(ctx, study.Progress{
		UserID:    telegramID,
		ItemKind:  domain.ItemKana,
		ItemKey:   seededKana,
		Direction: string(domain.DirectionForward),
		DueAt:     time.Now().Add(-time.Hour),
		LastSeen:  time.Now().Add(-2 * time.Hour),
	}); err != nil {
		t.Fatalf("seed due kana row: %v", err)
	}

	sessions := NewSessionStore(newMemorySessionRepo())
	t.Cleanup(sessions.Close)
	handler, err := newHandler(japaneseParams(japanese.Options{Quizzes: practice.Quizzes{Kana: practice.NewQuiz(domain.All)}}, Params{
		Scheduler: practice.NewScheduler(store),
		Allowlist: NewAllowlist(""),
		BotToken:  botToken,
		Sessions:  sessions,
	}))
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	srv := httptest.NewTLSServer(handler.serve(nil))
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := srv.Client()
	client.Jar = jar
	client.Timeout = 10 * time.Second
	siteURL, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse test server URL: %v", err)
	}

	// 1. A signed Telegram credential in the header mints a session cookie.
	initData := makeInitData(t, botToken, telegramID, nickname, time.Now())
	authResp, authBody := e2eDo(t, client, http.MethodPost, srv.URL+"/ui/api/auth", nil, map[string]string{initDataHeader: initData})
	if authResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /ui/api/auth status = %d, body: %s", authResp.StatusCode, authBody)
	}
	var auth AuthResponse
	if err := json.Unmarshal([]byte(authBody), &auth); err != nil {
		t.Fatalf("decode auth response: %v, body: %s", err, authBody)
	}
	if !auth.Authorized || auth.Nickname != nickname {
		t.Fatalf("auth response = %+v, want authorized %q", auth, nickname)
	}
	if cookies := jar.Cookies(siteURL); len(cookies) == 0 {
		t.Fatal("cookie jar holds nothing after login; the Set-Cookie never reached the client")
	}
	sess := sessionCookieFrom(t, authResp)
	if sess.Path != "/" || !sess.HttpOnly || !sess.Secure || sess.SameSite != http.SameSiteLaxMode || sess.MaxAge != int(telegramSession.length.Seconds()) {
		t.Errorf("session cookie flags = path %q httpOnly %v secure %v sameSite %v maxAge %d, want the shipped defaults",
			sess.Path, sess.HttpOnly, sess.Secure, sess.SameSite, sess.MaxAge)
	}

	// 2. The cookie admits the bootstrap endpoint, which reports the session.
	bootstrapResp, bootstrapBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/bootstrap", nil, nil)
	if bootstrapResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/bootstrap status = %d, body: %s", bootstrapResp.StatusCode, bootstrapBody)
	}
	if got := bootstrapResp.Header.Get("Cache-Control"); got != "no-store" {
		t.Errorf("bootstrap Cache-Control = %q, want no-store", got)
	}
	var bootstrap struct {
		HasSession bool
		AllowGuest bool
	}
	e2eDecodeData(t, bootstrapBody, "bootstrap", &bootstrap)
	if !bootstrap.HasSession || !bootstrap.AllowGuest {
		t.Errorf("bootstrap = %+v, want HasSession and AllowGuest", bootstrap)
	}

	// 3. Home reports the seeded due row from the real store.
	homeResp, homeBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/home", nil, nil)
	if homeResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/home status = %d, body: %s", homeResp.StatusCode, homeBody)
	}
	var home homeView
	e2eDecodeData(t, homeBody, "home", &home)
	if !home.TotalDue.Show || home.TotalDue.Count != 1 || !home.DueAvailable {
		t.Errorf("home due state = %+v, want one visible due item and an available CTA", home.TotalDue)
	}

	// 4. The mixed queue serves exactly the seeded item.
	quizResp, quizBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/quiz?kind=due", nil, nil)
	if quizResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/quiz?kind=due status = %d, body: %s", quizResp.StatusCode, quizBody)
	}
	var question japanese.KanaQuizView
	e2eDecodeData(t, quizBody, "quiz", &question)
	if question.Hiragana != seededKana || !question.FromDueQueue {
		t.Errorf("served question = %+v, want the seeded %q from the due queue", question, seededKana)
	}
	if question.NextHref != webpart.DueNextHref() {
		t.Errorf("question NextHref = %q, want %q", question.NextHref, webpart.DueNextHref())
	}

	// 5. Answering over HTTP records the row and keeps the run in the queue.
	answerResp, answerBody := e2eDo(t, client, http.MethodPost, srv.URL+"/ui/api/answer", url.Values{
		"kind":      {"kana"},
		"mode":      {string(question.Mode)},
		"direction": {string(question.Direction)},
		"set":       {"all"},
		"key":       {question.Hiragana},
		"picked":    {question.Answer},
		"input":     {"choice"},
		"due":       {"1"},
	}, nil)
	if answerResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /ui/api/answer status = %d, body: %s", answerResp.StatusCode, answerBody)
	}
	var result japanese.KanaAnswerView
	e2eDecodeData(t, answerBody, "result", &result)
	if !result.Correct || result.NextHref != webpart.DueNextHref() {
		t.Errorf("answer result = %+v, want correct with the due-queue href", result)
	}

	// 6. The queue is drained by that write, not by an empty start.
	drainedResp, drainedBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/quiz?kind=due", nil, nil)
	if drainedResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/quiz?kind=due after answer status = %d, body: %s", drainedResp.StatusCode, drainedBody)
	}
	if view := e2eDecodeView(t, drainedBody); view != "due_unavailable" {
		t.Errorf("queue after the only due row was answered rendered %q, want %q", view, "due_unavailable")
	}

	// 7. Stats renders from the same store.
	statsResp, statsBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/stats", nil, nil)
	if statsResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/stats status = %d, body: %s", statsResp.StatusCode, statsBody)
	}
	var stats statsView
	e2eDecodeData(t, statsBody, "stats", &stats)
	if len(stats.Sections) == 0 {
		t.Error("stats rendered no sections")
	}

	// 8. The health probe bypasses auth and logging.
	healthResp, healthBody := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/health", nil, nil)
	if healthResp.StatusCode != http.StatusOK || healthBody != "ok" {
		t.Errorf("GET /ui/health = %d %q, want 200 %q", healthResp.StatusCode, healthBody, "ok")
	}

	// 9. The composition under test includes rejectCrossOrigin: a browser-marked
	// cross-site mutation is refused before any handler runs.
	crossResp, crossBody := e2eDo(t, client, http.MethodPost, srv.URL+"/ui/api/answer", url.Values{}, map[string]string{
		"Origin":         "https://evil.example",
		"Sec-Fetch-Site": "cross-site",
	})
	if crossResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin POST status = %d, want 403, body: %s", crossResp.StatusCode, crossBody)
	}
	var apiErr struct{ Error string }
	if err := json.Unmarshal([]byte(crossBody), &apiErr); err != nil || apiErr.Error == "" {
		t.Errorf("cross-origin refusal is not the JSON error shape (err=%v), body: %s", err, crossBody)
	}
}

func e2eDo(t *testing.T, client *http.Client, method, target string, form url.Values, headers map[string]string) (*http.Response, string) {
	t.Helper()

	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, target, body)
	if err != nil {
		t.Fatalf("new request %s %s: %v", method, target, err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, target, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read %s %s body: %v", method, target, err)
	}
	return resp, string(raw)
}

// e2eDecodeView asserts the envelope view and returns it.
func e2eDecodeView(t *testing.T, body string) string {
	t.Helper()

	var view struct{ View string }
	if err := json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatalf("decode API envelope: %v, body: %s", err, body)
	}
	return view.View
}

// e2eDecodeData asserts the envelope view and unmarshals its data payload.
func e2eDecodeData(t *testing.T, body, wantView string, data any) {
	t.Helper()

	var envelope struct {
		View string
		Data json.RawMessage
	}
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatalf("decode API envelope: %v, body: %s", err, body)
	}
	if envelope.View != wantView {
		t.Fatalf("API view = %q, want %q, body: %s", envelope.View, wantView, body)
	}
	if err := json.Unmarshal(envelope.Data, data); err != nil {
		t.Fatalf("decode %q data: %v, body: %s", wantView, err, body)
	}
}

func sessionCookieFrom(t *testing.T, resp *http.Response) *http.Cookie {
	t.Helper()

	for _, c := range resp.Cookies() {
		if c.Name == sessionCookieName {
			return c
		}
	}
	t.Fatalf("no %q cookie in Set-Cookie headers %v", sessionCookieName, resp.Header.Values("Set-Cookie"))
	return nil
}
