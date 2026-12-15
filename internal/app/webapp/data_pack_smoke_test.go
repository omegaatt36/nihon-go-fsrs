package webapp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/datapack"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// smokeDataDirEnv names a generated Data Pack directory to smoke-test. The
// test skips when it is unset, so `go test ./...` needs no pack; the Open data
// pack workflow sets it after `task pack-open`.
const smokeDataDirEnv = "NIHONGO_SMOKE_DATA_DIR"

// smokePackFiles are the files `task pack-open` writes; each must load.
var smokePackFiles = []string{"words.json", "kanji.json", "particles.json", "cloze.json", "grammar-examples.json"}

// TestOpenDataPackSmoke loads a generated pack the way cmd/web does, serves it
// through the real handler chain, and checks that its content reaches the API.
// The minimum counts fit a full `task pack-open` build; the
// NIHONGO_SMOKE_MIN_* variables lower them to try the test on a small pack.
func TestOpenDataPackSmoke(t *testing.T) {
	dir := os.Getenv(smokeDataDirEnv)
	if dir == "" {
		t.Skipf("%s is not set", smokeDataDirEnv)
	}

	loaded, err := datapack.Load(dir)
	if err != nil {
		t.Fatalf("datapack.Load(%s): %v", dir, err)
	}
	for _, f := range smokePackFiles {
		if !slices.Contains(loaded.Files, f) {
			t.Errorf("pack file %s did not load (loaded: %v)", f, loaded.Files)
		}
	}
	if loaded.Attribution == "" {
		t.Error("pack has no ATTRIBUTION.md")
	}

	cat := loaded.Catalog
	counts := []struct {
		name string
		env  string
		got  int
		min  int
	}{
		{name: "words", env: "NIHONGO_SMOKE_MIN_WORDS", got: len(cat.Words), min: 5000},
		{name: "kanji", env: "NIHONGO_SMOKE_MIN_KANJI", got: len(cat.Kanji), min: 1500},
		{name: "particle sentences", env: "NIHONGO_SMOKE_MIN_PARTICLES", got: len(cat.Particles), min: 200},
		{name: "cloze sentences", env: "NIHONGO_SMOKE_MIN_CLOZE", got: len(cat.Cloze), min: 200},
		{name: "grammar points with pack sentences", env: "NIHONGO_SMOKE_MIN_GRAMMAR", got: len(cat.OpenGrammarDrill("")), min: 10},
	}
	for _, c := range counts {
		want := smokeMinimum(t, c.env, c.min)
		if c.got < want {
			t.Errorf("%s = %d, want at least %d", c.name, c.got, want)
		} else {
			t.Logf("%s = %d (>= %d)", c.name, c.got, want)
		}
	}
	if t.Failed() {
		t.FailNow()
	}

	ctx := context.Background()
	store, err := sqlite.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:): %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	sessions := NewSessionStore(store, sessionMaxAge)
	t.Cleanup(sessions.Close)

	quizzes := practice.BuildQuizzes(cat)
	handler, err := newHTTPHandler(Params{
		Quiz:                quizzes.Kana,
		WordQuiz:            quizzes.Word,
		VerbQuiz:            quizzes.Verb,
		AdjectiveQuiz:       quizzes.Adjective,
		ParticleQuiz:        quizzes.Particle,
		ClozeQuiz:           quizzes.Cloze,
		KanjiQuiz:           quizzes.Kanji,
		Scheduler:           practice.NewScheduler(store),
		SessionRepo:         store,
		Sessions:            sessions,
		Allowlist:           NewAllowlist(""),
		LocalUserID:         1,
		LearnerPreferences:  store,
		Courses:             store,
		Catalog:             cat,
		ReadingSources:      loaded.ReadingSources,
		DataPackFiles:       loaded.Files,
		DataPackAttribution: loaded.Attribution,
	})
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookiejar.New: %v", err)
	}
	client := srv.Client()
	client.Jar = jar
	client.Timeout = 30 * time.Second

	resp, body := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/about", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /ui/api/about status = %d, body: %s", resp.StatusCode, body)
	}
	var about struct {
		Data aboutView `json:"data"`
	}
	if err := json.Unmarshal([]byte(body), &about); err != nil {
		t.Fatalf("decode /ui/api/about: %v", err)
	}
	if about.Data.Words != len(cat.Words) || about.Data.Kanji != len(cat.Kanji) {
		t.Errorf("about serves %d words and %d kanji, pack has %d and %d", about.Data.Words, about.Data.Kanji, len(cat.Words), len(cat.Kanji))
	}
	for _, f := range smokePackFiles {
		if !slices.Contains(about.Data.PackFiles, f) {
			t.Errorf("about does not list %s (PackFiles: %v)", f, about.Data.PackFiles)
		}
	}
	if about.Data.PackAttribution == "" {
		t.Error("about serves no pack attribution")
	}

	resp, body = e2eDo(t, client, http.MethodPost, srv.URL+"/ui/api/auth?local=true", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local sign-in status = %d, body: %s", resp.StatusCode, body)
	}

	// Particle and cloze questions exist only with a pack, so serving them shows
	// the pack's sentences reached the question engines.
	for _, kind := range []string{"vocab", "kanji", "particle", "cloze"} {
		t.Run(kind, func(t *testing.T) {
			resp, body := e2eDo(t, client, http.MethodGet, srv.URL+"/ui/api/quiz?kind="+kind, nil, nil)
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET /ui/api/quiz?kind=%s status = %d, body: %s", kind, resp.StatusCode, body)
			}
			var quiz struct {
				Data struct {
					Prompt  string
					Options []string
				} `json:"data"`
			}
			if err := json.Unmarshal([]byte(body), &quiz); err != nil {
				t.Fatalf("decode quiz %s: %v", kind, err)
			}
			if quiz.Data.Prompt == "" || len(quiz.Data.Options) < 2 {
				t.Errorf("quiz %s has no usable question: %s", kind, body)
			}
		})
	}
}

// smokeMinimum returns the minimum count set in env, or def when env is unset.
func smokeMinimum(t *testing.T, env string, def int) int {
	t.Helper()
	v := os.Getenv(env)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		t.Fatalf("%s=%q: want a non-negative integer", env, v)
	}
	return n
}
