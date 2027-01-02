package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/hosting"
)

type learner struct {
	t      *testing.T
	origin string
	cookie *http.Cookie
}

func (l *learner) do(method, path string, form url.Values, into any) *http.Response {
	l.t.Helper()
	req, err := http.NewRequestWithContext(l.t.Context(), method, l.origin+path, strings.NewReader(form.Encode()))
	if err != nil {
		l.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if l.cookie != nil {
		req.AddCookie(l.cookie)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		l.t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		l.t.Fatalf("%s %s = %s", method, path, res.Status)
	}
	if into != nil {
		body := struct{ Data any }{into}
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			l.t.Fatalf("%s %s: %v", method, path, err)
		}
	}
	return res
}

func start(t *testing.T, config hosting.Config) (string, func()) {
	t.Helper()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	config.UIListen = free.Addr().String()
	free.Close()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- run(ctx, config, "testdata") }()
	origin := "http://" + config.UIListen
	for range 100 {
		res, err := http.Get(origin + "/ui/health")
		if err == nil {
			res.Body.Close()
			break
		}
		select {
		case err := <-done:
			t.Fatalf("the app stopped at start-up: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
	}
	return origin, func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("stop: %v", err)
		}
	}
}

func signIn(t *testing.T, origin string) *learner {
	t.Helper()
	l := &learner{t: t, origin: origin}
	cookies := l.do(http.MethodPost, "/ui/api/auth?local=true", nil, nil).Cookies()
	if len(cookies) != 1 {
		t.Fatalf("sign-in set %d cookies, want 1", len(cookies))
	}
	l.cookie = cookies[0]
	return l
}

func (l *learner) learned(kind string) (have, total int) {
	l.t.Helper()
	var stats struct {
		Sections []struct {
			Kind  string
			Bands []struct{ Count int }
		}
	}
	l.do(http.MethodGet, "/ui/api/stats", nil, &stats)
	for _, s := range stats.Sections {
		for _, b := range s.Bands {
			total += b.Count
			if s.Kind == kind {
				have += b.Count
			}
		}
	}
	return have, total
}

func TestALearnerAnswersAndComesBack(t *testing.T) {
	config := hosting.Config{DBPath: filepath.Join(t.TempDir(), "spanish.db"), LocalUserID: 1}
	origin, stop := start(t, config)
	l := signIn(t, origin)

	var boot struct {
		AppName  string
		Language struct{ Target string }
	}
	l.do(http.MethodGet, "/ui/api/bootstrap", nil, &boot)
	if boot.AppName != "Spanish" || boot.Language.Target != "es" {
		t.Errorf("bootstrap = %+v, want this app and its language", boot)
	}

	kinds := []string{"question_word", "lesson_word", "sentence"}
	for i, kind := range kinds {
		var q struct {
			Direction, Answer, ItemKey string
			Options                    []string
		}
		l.do(http.MethodGet, "/ui/api/quiz?kind="+kind, nil, &q)
		if len(q.Options) != 4 {
			t.Fatalf("%s question = %+v, want four options", kind, q)
		}
		var result struct{ Correct bool }
		l.do(http.MethodPost, "/ui/api/answer", url.Values{
			"kind": {kind}, "key": {q.ItemKey}, "direction": {q.Direction}, "picked": {q.Answer}, "request_id": {kind},
		}, &result)
		if !result.Correct {
			t.Errorf("%s: %q was graded wrong", kind, q.Answer)
		}
		if have, total := l.learned(kind); have != 1 || total != i+1 {
			t.Errorf("after %s the stats count %d of its cards and %d in all, want 1 and %d", kind, have, total, i+1)
		}
	}
	stop()

	origin, stop = start(t, config)
	defer stop()
	l = signIn(t, origin)
	if _, total := l.learned(""); total != len(kinds) {
		t.Errorf("after a restart the stats count %d cards, want %d", total, len(kinds))
	}
}

func TestALearnerSignsInWithACodeOnAServer(t *testing.T) {
	config := hosting.Config{DBPath: filepath.Join(t.TempDir(), "spanish.db"), AllowedUserIDs: "5", AdminUserID: "5"}
	origin, stop := start(t, config)
	defer stop()
	var out strings.Builder
	if err := config.SignInCode(t.Context(), 0, &out); err != nil {
		t.Fatal(err)
	}
	code := regexp.MustCompile(`account 5: (\S+)`).FindStringSubmatch(out.String())
	if code == nil {
		t.Fatalf("sign-in-code wrote %q, want a code for account 5", out.String())
	}
	for _, try := range []struct {
		code string
		want int
	}{{"wrong", http.StatusForbidden}, {code[1], http.StatusOK}} {
		body, err := json.Marshal(map[string]string{"code": try.code})
		if err != nil {
			t.Fatal(err)
		}
		res, err := http.Post(origin+"/ui/api/auth/otp", "application/json", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != try.want {
			t.Errorf("signing in with %q = %d, want %d", try.code, res.StatusCode, try.want)
		}
	}
}

func TestTheGuideQuotesThisApp(t *testing.T) {
	var app string
	for _, name := range []string{"main.go", "spanish.go", "testdata/first-words.json"} {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		app += string(src)
	}
	block := regexp.MustCompile("(?s)```(?:go|json)\n(.*?)```")
	for _, page := range []string{"../../docs/own-app.md", "../../docs/zh-TW/own-app.md"} {
		text, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		quotes := block.FindAllSubmatch(text, -1)
		if len(quotes) == 0 {
			t.Errorf("%s quotes no code", page)
		}
		for _, quote := range quotes {
			if !strings.Contains(app, string(quote[1])) {
				t.Errorf("%s quotes code that this app does not have:\n%s", page, quote[1])
			}
		}
	}
}
