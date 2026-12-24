package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

func TestAPIHomeAuthentication(t *testing.T) {
	h := newTestHandler(t)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, tc := range []struct {
		name, session string
		status        int
	}{
		{"anonymous", "", http.StatusUnauthorized},
		{"session", "test-session", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
			if tc.session != "" {
				req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: tc.session})
			}
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body.String())
			}
			if !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
				t.Fatalf("not JSON: %s", rec.Header().Get("Content-Type"))
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if tc.session != "" && body["view"] != "home" {
				t.Fatalf("view = %v", body["view"])
			}
			if tc.session == "" && body["error"] == nil {
				t.Fatal("missing error")
			}
		})
	}
}

func TestAPIAnswerUnknownItemDoesNotPersist(t *testing.T) {
	h, store := newGuestTestHandlerWithDB(t, true)
	putSession(t, h.sessions, "api-session", 42)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	form := url.Values{"kind": {"kana"}, "key": {"forged-item"}, "picked": {"あ"}}
	req := httptest.NewRequest(http.MethodPost, "/ui/api/answer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "api-session"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
	}
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == "" {
		t.Fatalf("want a JSON error, got %s (%v)", rec.Body.String(), err)
	}
	_, found, err := store.Get(t.Context(), 42, domain.ItemKana, "forward", "forged-item")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("forged item persisted")
	}
}

func TestAPIAnswerPersistsForAuthenticatedUser(t *testing.T) {
	h, store := newGuestTestHandlerWithDB(t, true)
	putSession(t, h.sessions, "api-user", 42)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	form := url.Values{"kind": {"kana"}, "key": {"あ"}, "direction": {"forward"}, "picked": {"あ"}, "user_id": {"999"}}
	req := httptest.NewRequest(http.MethodPost, "/ui/api/answer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "api-user"})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
	}
	p, found, err := store.Get(t.Context(), 42, domain.ItemKana, "forward", "あ")
	if err != nil {
		t.Fatal(err)
	}
	if !found || p.Correct != 1 {
		t.Fatalf("authenticated user progress not updated: %+v, found=%v", p, found)
	}
	_, found, err = store.Get(t.Context(), 999, domain.ItemKana, "forward", "あ")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("client supplied user ID received progress")
	}
}

func TestAPIProtectedRoutesRejectAnonymous(t *testing.T) {
	h := newTestHandler(t)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	for _, route := range []string{"GET home", "GET params", "GET preferences", "POST preferences", "GET exam-plan", "GET grammar", "GET reminder", "GET quiz", "POST answer", "GET stats", "GET browse", "GET browse/item", "POST browse/item/mark", "GET review", "POST summary", "POST daily-plan", "POST daily-plan/more", "POST reminder"} {
		t.Run(route, func(t *testing.T) {
			parts := strings.SplitN(route, " ", 2)
			req := httptest.NewRequest(parts[0], "/ui/api/"+parts[1], nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
			}
			var body struct{ Error string }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error == "" {
				t.Fatal("missing error")
			}
		})
	}

	t.Run("panic english locale", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
		req.Header.Set("X-Nihongo-Locale", "en")
		rec := httptest.NewRecorder()
		recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
		var body struct{ Error string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Error != "Internal Server Error" {
			t.Fatalf("panic EN error = %q, want %q", body.Error, "Internal Server Error")
		}
	})
}

func TestAPICrossOriginAndPanicErrorsAreJSON(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.Handler
		status  int
	}{
		{"cross-origin", rejectCrossOrigin(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Fatal("cross-origin reached mutation") })), http.StatusForbidden},
		{"panic", recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("test") })), http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/ui/api/answer", nil)
			req.Header.Set("Sec-Fetch-Site", "cross-site")
			req.Header.Set("Origin", "https://other.example")
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d", rec.Code)
			}
			var body struct{ Error string }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error == "" {
				t.Fatal("missing error")
			}
		})
	}

	t.Run("panic english locale", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/ui/api/home", nil)
		req.Header.Set("X-Nihongo-Locale", "en")
		rec := httptest.NewRecorder()
		recoverPanics(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") })).ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status=%d", rec.Code)
		}
		var body struct{ Error string }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if body.Error != "Internal Server Error" {
			t.Fatalf("panic EN error = %q, want %q", body.Error, "Internal Server Error")
		}
	})
}

func TestAPIBootstrapDoesNotLeakSession(t *testing.T) {
	h := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "test-session"})
	rec := httptest.NewRecorder()
	h.handleBootstrap(rec, req)
	var body struct {
		View string
		Data struct {
			HasSession bool
			AllowGuest bool
			Kana       []map[string]string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.View != "bootstrap" || !body.Data.HasSession || !body.Data.AllowGuest || len(body.Data.Kana) == 0 {
		t.Fatalf("invalid bootstrap: %+v", body)
	}
	if strings.Contains(rec.Body.String(), "test-session") {
		t.Fatal("session token leaked in JSON")
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("bootstrap may be cached")
	}
}

// The web app takes the target language and speech voice from the bootstrap
// response, so a deployment that does not name its language gets Japanese.
func TestAPIBootstrapCarriesStudyLanguage(t *testing.T) {
	h := newTestHandler(t)
	rec := httptest.NewRecorder()
	h.handleBootstrap(rec, httptest.NewRequest(http.MethodGet, "/ui/api/bootstrap", nil))
	var body struct {
		Data struct {
			Language studyLanguageView
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	got := body.Data.Language
	if got.Target != "ja" || got.SpeechVoice != "ja-JP" || got.Reading != domain.ReadingFurigana || strings.Join(got.LearnerLanguages, ",") != "en,zh-TW" {
		t.Errorf("bootstrap language = %+v, want Japanese", got)
	}
}

// A server must offer drills the registry can serve.
func TestNewHandlerRejectsUnservableDrills(t *testing.T) {
	tests := []struct {
		name   string
		drills []study.ItemKind
	}{
		{"none", []study.ItemKind{}},
		{"unregistered", []study.ItemKind{domain.ItemShadow}},
		{"listed twice", []study.ItemKind{domain.ItemSentence, domain.ItemSentence}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sessions := NewSessionStore(newMemorySessionRepo())
			t.Cleanup(sessions.Close)
			if _, err := newJapaneseHandler(practice.Quizzes{}, Params{Allowlist: NewAllowlist(""), Sessions: sessions, Drills: tt.drills}); err == nil || !strings.Contains(err.Error(), "drill") {
				t.Errorf("newHandler error = %v, want the drills rejected", err)
			}
		})
	}
}

// A study language that is given but incomplete is rejected at startup
// instead of falling back to Japanese.
func TestNewHandlerRejectsAnIncompleteStudyLanguage(t *testing.T) {
	tests := []struct {
		name string
		lang domain.StudyLanguage
	}{
		{"no target", domain.StudyLanguage{LearnerLanguages: []string{"zh-TW"}, Reading: domain.ReadingIPA, SpeechVoice: "en-US"}},
		{"no speech voice", domain.StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: domain.ReadingIPA}},
		{"blank learner language", domain.StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{""}, Reading: domain.ReadingIPA, SpeechVoice: "en-US"}},
		{"no tutor instructions", domain.StudyLanguage{Target: "en", Name: "English", LearnerLanguages: []string{"zh-TW"}, Reading: domain.ReadingIPA, SpeechVoice: "en-US"}},
	}
	start := func(t *testing.T, lang *domain.StudyLanguage) error {
		t.Helper()
		sessions := NewSessionStore(newMemorySessionRepo())
		t.Cleanup(sessions.Close)
		_, err := newJapaneseHandler(practice.Quizzes{}, Params{Allowlist: NewAllowlist(""), Sessions: sessions, Language: lang})
		return err
	}
	if err := start(t, &englishForMandarin); err != nil {
		t.Fatalf("newHandler rejected a complete study language: %v", err)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := start(t, &tt.lang); err == nil || !strings.Contains(err.Error(), "study language") {
				t.Errorf("newHandler error = %v, want the incomplete study language rejected", err)
			}
		})
	}
}

func TestAPIFeatureGates(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled unauthorized"
		}
		t.Run(name, func(t *testing.T) {
			h := newTestHandler(t)
			h.devMode = false
			if enabled {
				h.adminID = 42
				h.ai = testAI(t, newFakeGemini(t, http.StatusOK, `{}`), newFakeAIUsage(), nil)
			}
			mux := http.NewServeMux()
			h.registerRoutes(mux)
			for _, route := range []string{"GET admin", "POST admin/remind", "GET live", "POST live-token"} {
				parts := strings.SplitN(route, " ", 2)
				req := httptest.NewRequest(parts[0], "/ui/api/"+parts[1], nil)
				rec := httptest.NewRecorder()
				mux.ServeHTTP(rec, req)
				want := http.StatusNotFound
				if enabled {
					want = http.StatusForbidden
					if strings.Contains(route, "live") {
						want = http.StatusUnauthorized
					}
				}
				if rec.Code != want {
					t.Fatalf("%s status=%d want=%d: %s", route, rec.Code, want, rec.Body.String())
				}
				var body struct{ Error string }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body.Error == "" {
					t.Fatal("missing error")
				}
			}
			if enabled {
				putSession(t, h.sessions, "guest-live", -123)
				for _, route := range []string{"GET live", "POST live-token"} {
					parts := strings.SplitN(route, " ", 2)
					req := httptest.NewRequest(parts[0], "/ui/api/"+parts[1], nil)
					req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "guest-live"})
					rec := httptest.NewRecorder()
					mux.ServeHTTP(rec, req)
					if rec.Code != http.StatusForbidden {
						t.Fatalf("guest %s status=%d", route, rec.Code)
					}
				}
			}
		})
	}
}

func TestAPICrossOriginRegisteredMutationDoesNotPersist(t *testing.T) {
	h, store := newGuestTestHandlerWithDB(t, true)
	putSession(t, h.sessions, "cross-site-user", 42)
	mux := http.NewServeMux()
	h.registerRoutes(mux)
	form := url.Values{"hiragana": {"あ"}, "direction": {"forward"}, "correct": {"あ"}, "picked": {"あ"}}
	req := httptest.NewRequest(http.MethodPost, "https://app.example/ui/api/answer", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "https://other.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "cross-site-user"})
	rec := httptest.NewRecorder()
	rejectCrossOrigin(mux).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status=%d: %s", rec.Code, rec.Body.String())
	}
	var body struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error == "" {
		t.Fatal("missing error")
	}
	_, found, err := store.Get(t.Context(), 42, domain.ItemKana, "forward", "あ")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("cross-origin mutation persisted progress")
	}
}

type failingReminderSettingsStore struct{}

func (failingReminderSettingsStore) Get(context.Context, int64) (domain.ReminderSettings, error) {
	return domain.ReminderSettings{}, errors.New("storage unavailable")
}

func (failingReminderSettingsStore) Save(context.Context, int64, domain.ReminderSettings) error {
	return errors.New("storage unavailable")
}

func TestAPIReminderErrorStatuses(t *testing.T) {
	for _, tc := range []struct {
		name, method, form string
		failure            bool
		status             int
	}{
		{"load failure", http.MethodGet, "", true, http.StatusInternalServerError},
		{"save failure", http.MethodPost, "time=05%3A30&timezone=Asia%2FTaipei", true, http.StatusInternalServerError},
		{"validation", http.MethodPost, "time=5%3A30&timezone=Asia%2FTaipei", false, http.StatusUnprocessableEntity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			h.reminderSettings = newFakeSettingsStore()
			if tc.failure {
				h.reminderSettings = failingReminderSettingsStore{}
			}
			mux := http.NewServeMux()
			h.registerRoutes(mux)
			req := httptest.NewRequest(tc.method, "/ui/api/reminder", strings.NewReader(tc.form))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "test-session"})
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != tc.status {
				t.Fatalf("status=%d want=%d: %s", rec.Code, tc.status, rec.Body.String())
			}
			var body struct {
				View string
				Data struct {
					Error string
					Saved bool
				}
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Data.Error == "" || body.Data.Saved {
				t.Fatal("failure must include error, not saved confirmation")
			}
		})
	}
}

func TestAPIAdminFailureStatuses(t *testing.T) {
	for _, tc := range []struct {
		name, method string
		source       *statusSourceStub
		trigger      *triggerStub
	}{
		{"status load", http.MethodGet, &statusSourceStub{err: errors.New("storage unavailable")}, &triggerStub{}},
		{"trigger", http.MethodPost, &statusSourceStub{}, &triggerStub{err: errors.New("cycle unavailable")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newAdminReminderHandler(t, 42, false, tc.source, tc.trigger)
			mux := http.NewServeMux()
			h.registerRoutes(mux)
			path := "/ui/api/admin"
			if tc.method == http.MethodPost {
				path += "/remind"
			}
			req := authenticatedTestRequest(tc.method, path, nil)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status=%d want=500: %s", rec.Code, rec.Body.String())
			}
			var body struct {
				View string
				Data adminView
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.View != "admin" || (body.Data.StatusError == "" && body.Data.TriggerError == "") {
				t.Fatal("admin error view missing")
			}
		})
	}
}
