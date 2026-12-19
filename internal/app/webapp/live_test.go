package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// fakeGemini stands in for the auth_tokens endpoint and records the request it served.
type fakeGemini struct {
	client  *http.Client
	gotKey  string
	gotBody map[string]any
}

func newFakeGemini(t *testing.T, status int, reply string) *fakeGemini {
	t.Helper()
	f := &fakeGemini{}
	f.client = &http.Client{Transport: liveTransportFunc(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		f.gotKey = r.Header.Get("x-goog-api-key")
		if r.Method != http.MethodPost {
			t.Errorf("upstream method = %s, want POST", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&f.gotBody); err != nil {
			t.Errorf("upstream body is not JSON: %v", err)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
		return w.Result(), nil
	})}
	return f
}

func newLiveTestHandler(t *testing.T, devMode bool, allowed string, gemini *fakeGemini) *Handler {
	t.Helper()
	h, err := newHandler(Params{
		Allowlist:       NewAllowlist(allowed),
		DevMode:         devMode,
		Sessions:        NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey:    "secret-key",
		GeminiLiveModel: "live-model",
		AIUsage:         newFakeAIUsage(),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	h.live.tokenURL = "https://gemini.invalid/auth_tokens"
	h.live.client = gemini.client
	return h
}

// signIn attaches a fresh session for userID; dev mode needs one too since browser sign-in.
func signIn(h *Handler, req *http.Request, userID int64) {
	sid, _ := h.sessions.NewID()
	if err := h.sessions.Put(req.Context(), sid, userID); err != nil {
		panic(err)
	}
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sid})
}

func postLiveToken(h *Handler, userID int64) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/ui/api/live-token", nil)
	signIn(h, req, userID)
	rec := httptest.NewRecorder()
	h.handleLiveToken(rec, req)
	return rec
}

func TestLiveTokenMintsLockedSingleUseToken(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/abc123"}`)
	h := newLiveTestHandler(t, true, "", gemini)

	rec := postLiveToken(h, 0)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
	}

	var got liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("response is not JSON: %v", err)
	}
	if got.Token != "auth_tokens/abc123" || got.Model != "models/live-model" {
		t.Errorf("token/model = %q/%q, want auth_tokens/abc123 and models/live-model", got.Token, got.Model)
	}
	if !strings.Contains(got.SystemInstruction, "今天還沒練習任何項目") {
		t.Errorf("SystemInstruction lacks the empty-day line:\n%s", got.SystemInstruction)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if ttl := time.Until(got.ExpiresAt); ttl <= 0 || ttl > liveSessionTTL {
		t.Errorf("ExpiresAt is %v away, want within (0, %v]", ttl, liveSessionTTL)
	}

	if gemini.gotKey != "secret-key" {
		t.Errorf("upstream api key header = %q, want secret-key", gemini.gotKey)
	}
	if gemini.gotBody["uses"] != float64(1) {
		t.Errorf("uses = %v, want 1", gemini.gotBody["uses"])
	}
	constraints, _ := gemini.gotBody["bidiGenerateContentSetup"].(map[string]any)
	if constraints["model"] != "models/live-model" {
		t.Errorf("constraint model = %v, want models/live-model", constraints["model"])
	}
	config, _ := constraints["generationConfig"].(map[string]any)
	modalities, _ := config["responseModalities"].([]any)
	if len(modalities) != 1 || modalities[0] != "AUDIO" || gemini.gotBody["fieldMask"] != "model,generationConfig.responseModalities" {
		t.Errorf("invalid locked configuration: %v", gemini.gotBody)
	}
	if strings.Contains(rec.Body.String(), "secret-key") {
		t.Error("response leaks the API key")
	}
}

func TestLiveTokenUpstreamFailure(t *testing.T) {
	tests := []struct {
		name   string
		status int
		reply  string
	}{
		{"upstream error status", http.StatusForbidden, `{"error":"denied"}`},
		{"token missing from reply", http.StatusOK, `{}`},
		{"reply is not JSON", http.StatusOK, `oops`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newLiveTestHandler(t, true, "", newFakeGemini(t, tt.status, tt.reply))
			if rec := postLiveToken(h, 0); rec.Code != http.StatusBadGateway {
				t.Errorf("status = %d, want 502", rec.Code)
			}
			if h.live.pending != 0 || len(h.live.issued) != 0 || !h.live.users[0].activeUntil.IsZero() {
				t.Error("upstream failure retained a session or issuance reservation")
			}
			if rec := postLiveToken(h, 0); rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
				t.Errorf("retry status = %d, Retry-After = %q", rec.Code, rec.Header().Get("Retry-After"))
			}
		})
	}
}

// Every token is billable, so only a restricted allowlist's own users may mint one.
func TestLiveTokenAuthorization(t *testing.T) {
	tests := []struct {
		name    string
		allowed string
		userID  int64
		want    int
	}{
		{"unrestricted allowlist", "", 42, http.StatusForbidden},
		{"allowlisted user", "42", 42, http.StatusOK},
		{"user outside the allowlist", "42", 7, http.StatusForbidden},
		{"guest session", "42", -5, http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newLiveTestHandler(t, false, tt.allowed, newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
			if rec := postLiveToken(h, tt.userID); rec.Code != tt.want {
				t.Errorf("status = %d, want %d; body: %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}

func TestLiveAdminAuthorization(t *testing.T) {
	for _, tt := range []struct {
		name   string
		userID int64
		want   int
	}{
		{"admin", 42, http.StatusOK},
		{"other signed-in user", 7, http.StatusForbidden},
		{"guest", -5, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
			h.adminID = 42
			if rec := postLiveToken(h, tt.userID); rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestLivePage(t *testing.T) {
	t.Run("renders the voice chat shell for an allowed learner", func(t *testing.T) {
		h := newLiveTestHandler(t, true, "", newFakeGemini(t, http.StatusOK, `{}`))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ui/live", nil)
		signIn(h, req, 0)
		h.handleLivePage(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
		}
		if got := decodeEnvelope[struct{}](t, rec).View; got != "live" {
			t.Errorf("view = %q, want live", got)
		}
	})

	t.Run("refuses an unrestricted allowlist", func(t *testing.T) {
		h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{}`))
		req := httptest.NewRequest(http.MethodGet, "/ui/live", nil)
		signIn(h, req, 42)
		rec := httptest.NewRecorder()
		h.handleLivePage(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("status = %d, want 403", rec.Code)
		}
	})
}

func TestHomeLiveEntry(t *testing.T) {
	home := func(h *Handler) homeView {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/ui/home", nil)
		signIn(h, req, 0)
		h.handleHome(rec, req)
		return decodeEnvelope[homeView](t, rec).Data
	}
	if home(newTestHandler(t)).LiveAvailable {
		t.Error("home offers the voice chat although no Gemini key is configured")
	}
	if !home(newLiveTestHandler(t, true, "", newFakeGemini(t, http.StatusOK, `{}`))).LiveAvailable {
		t.Error("home lacks the voice chat entry although it is configured and allowed")
	}
}

func TestLiveDisabledWithoutAPIKey(t *testing.T) {
	h := newTestHandler(t)
	if h.live != nil {
		t.Error("live endpoint exists without a Gemini API key")
	}
}

func TestLiveEmptyModelUsesDefault(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/default"}`)
	h, err := newHandler(Params{
		Allowlist:    NewAllowlist(""),
		DevMode:      true,
		Sessions:     NewSessionStore(newMemorySessionRepo(), sessionMaxAge),
		GeminiAPIKey: "secret-key",
		AIUsage:      newFakeAIUsage(),
	})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(h.sessions.Close)
	h.live.tokenURL = "https://gemini.invalid/auth_tokens"
	h.live.client = gemini.client

	rec := postLiveToken(h, 0)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
	}
	var got liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Model != "models/"+defaultGeminiLiveModel {
		t.Errorf("Model = %q, want models/%s", got.Model, defaultGeminiLiveModel)
	}
}

func TestLiveSystemInstruction(t *testing.T) {
	t.Run("lists items with flags and the omitted note", func(t *testing.T) {
		got := japaneseCoach(practice.Digest{
			Day:    "2026-11-02",
			Streak: 3,
			Due:    12,
			Items: []practice.DigestItem{
				{Kind: domain.ItemVocab, Text: "食べる（たべる）", Meaning: "to eat", Correct: 3, Wrong: 1, Learning: true, Weak: true},
				{Kind: domain.ItemKana, Text: "あ・ア", Correct: 5},
			},
			Omitted: 2,
		}, "zh-TW")
		for _, want := range []string{
			"今天（2026-11-02）的學習紀錄：連續學習 3 天，目前待複習 12 題。",
			"- [單字] 食べる（たべる） = to eat　還在學習中　標記為弱點　答對3／答錯1",
			"- [五十音] あ・ア　答對5／答錯0",
			"（另有 2 個項目未列出）",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("instruction missing %q:\n%s", want, got)
			}
		}
	})

	t.Run("empty day", func(t *testing.T) {
		got := japaneseCoach(practice.Digest{Day: "2026-11-02"}, "zh-TW")
		if !strings.Contains(got, "今天還沒練習任何項目") || strings.Contains(got, "累計答錯多的排前面") {
			t.Errorf("empty-day instruction wrong:\n%s", got)
		}
	})

	t.Run("shadowing stays apart from reviews", func(t *testing.T) {
		d := practice.Digest{Day: "2026-11-02", Due: 0, ShadowDue: 4}
		zh := japaneseCoach(d, "zh-TW")
		en := japaneseCoach(d, "en")
		for got, want := range map[string]string{
			zh: "目前待複習 0 題。\n另有 4 句閱讀句子到期，可以跟讀複習。",
			en: "0 items currently due for review.\n4 reading sentences are also due for shadowing.",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("instruction missing %q:\n%s", want, got)
			}
		}
		if got := japaneseCoach(practice.Digest{Day: "2026-11-02"}, "zh-TW"); strings.Contains(got, "跟讀") {
			t.Errorf("instruction mentions shadowing with none due:\n%s", got)
		}
	})
}

type fakeLiveSessions struct {
	started    []domain.LiveSession
	saved      []domain.LiveTurn
	savedID    int64
	savedUser  int64
	saveFound  bool
	startError error
}

func (f *fakeLiveSessions) StartLiveSession(_ context.Context, userID int64, _ time.Time, model, instruction string) (int64, error) {
	if f.startError != nil {
		return 0, f.startError
	}
	f.started = append(f.started, domain.LiveSession{UserID: userID, Model: model, SystemInstruction: instruction})
	return int64(len(f.started)), nil
}

func (f *fakeLiveSessions) SaveLiveTranscript(_ context.Context, userID, id int64, turns []domain.LiveTurn) (bool, error) {
	f.savedUser, f.savedID, f.saved = userID, id, turns
	return f.saveFound, nil
}

func (f *fakeLiveSessions) RecentLiveSessions(context.Context, int) ([]domain.LiveSession, error) {
	return f.started, nil
}

func TestLiveTokenRecordsSession(t *testing.T) {
	h := newLiveTestHandler(t, false, "42", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
	store := &fakeLiveSessions{}
	h.liveSessions = store

	rec := postLiveToken(h, 42)
	var got liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d, err %v, body: %s", rec.Code, err, rec.Body.String())
	}
	if got.SessionID != 1 || len(store.started) != 1 || store.started[0].UserID != 42 || store.started[0].SystemInstruction != got.SystemInstruction {
		t.Errorf("recorded %+v for response session %d", store.started, got.SessionID)
	}
}

func TestLiveTokenStoreFailureStillStartsConversation(t *testing.T) {
	h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
	h.adminID = 42
	h.liveSessions = &fakeLiveSessions{startError: errors.New("disk full")}
	rec := postLiveToken(h, 42)
	var got liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.SessionID != 0 || got.Token == "" {
		t.Fatalf("status %d, session %d, err %v; want a token without a session id", rec.Code, got.SessionID, err)
	}
}

func TestLiveAdminSkipsReservation(t *testing.T) {
	h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{"name":"t"}`))
	h.adminID = 42
	for i := range liveIssuanceLimit + 1 {
		if rec := postLiveToken(h, 42); rec.Code != http.StatusOK {
			t.Fatalf("admin token %d status = %d, want 200", i, rec.Code)
		}
	}
	if len(h.live.users) != 0 || len(h.live.issued) != 0 {
		t.Errorf("admin consumed reservations: users %d, issued %d", len(h.live.users), len(h.live.issued))
	}
}

func TestLiveTranscript(t *testing.T) {
	post := func(h *Handler, userID int64, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/ui/api/live-transcript", strings.NewReader(body))
		signIn(h, req, userID)
		rec := httptest.NewRecorder()
		h.handleLiveTranscript(rec, req)
		return rec
	}
	newHandler := func() (*Handler, *fakeLiveSessions) {
		h := newLiveTestHandler(t, false, "42", newFakeGemini(t, http.StatusOK, `{}`))
		store := &fakeLiveSessions{saveFound: true}
		h.liveSessions = store
		return h, store
	}
	good := `{"session_id":3,"turns":[{"role":"model","text":"こんにちは"},{"role":"user","text":"你好"}]}`

	t.Run("stores the learner's own transcript", func(t *testing.T) {
		h, store := newHandler()
		if rec := post(h, 42, good); rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, body: %s", rec.Code, rec.Body.String())
		}
		if store.savedUser != 42 || store.savedID != 3 || len(store.saved) != 2 {
			t.Errorf("saved user %d session %d turns %d", store.savedUser, store.savedID, len(store.saved))
		}
	})
	t.Run("unknown session", func(t *testing.T) {
		h, store := newHandler()
		store.saveFound = false
		if rec := post(h, 42, good); rec.Code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", rec.Code)
		}
	})
	t.Run("rejects malformed uploads", func(t *testing.T) {
		for name, body := range map[string]string{
			"not JSON":     `oops`,
			"no session":   `{"turns":[]}`,
			"unknown role": `{"session_id":3,"turns":[{"role":"system","text":"x"}]}`,
		} {
			h, store := newHandler()
			if rec := post(h, 42, body); rec.Code != http.StatusBadRequest || store.saved != nil {
				t.Errorf("%s: status = %d, saved %v; want 400 and nothing saved", name, rec.Code, store.saved)
			}
		}
	})
	t.Run("refuses a user outside the allowlist", func(t *testing.T) {
		h, store := newHandler()
		if rec := post(h, 7, good); rec.Code != http.StatusForbidden || store.saved != nil {
			t.Errorf("status = %d, want 403", rec.Code)
		}
	})
}

func TestAdminLiveSessions(t *testing.T) {
	get := func(userID int64) *httptest.ResponseRecorder {
		h := newLiveTestHandler(t, false, "", newFakeGemini(t, http.StatusOK, `{}`))
		h.adminID = 42
		h.liveSessions = &fakeLiveSessions{started: []domain.LiveSession{{ID: 1, UserID: 42, Turns: []domain.LiveTurn{{Role: "user", Text: "こんにちは"}}}}}
		req := httptest.NewRequest(http.MethodGet, "/ui/api/admin/live-sessions", nil)
		signIn(h, req, userID)
		rec := httptest.NewRecorder()
		h.handleAdminLiveSessions(rec, req)
		return rec
	}
	if rec := get(42); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "こんにちは") {
		t.Errorf("admin status = %d, body: %s", rec.Code, rec.Body.String())
	}
	if rec := get(7); rec.Code != http.StatusForbidden {
		t.Errorf("non-admin status = %d, want 403", rec.Code)
	}
}

func TestLiveSpeakingMission(t *testing.T) {
	gemini := newFakeGemini(t, http.StatusOK, `{"name":"auth_tokens/abc123"}`)
	h := newLiveTestHandler(t, true, "", gemini)
	post := func(scene string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/ui/api/live-token?mission="+scene, nil)
		signIn(h, req, 0)
		rec := httptest.NewRecorder()
		h.handleLiveToken(rec, req)
		return rec
	}
	if rec := post("unknown"); rec.Code != http.StatusBadRequest || gemini.gotBody != nil {
		t.Fatal("unknown scene must fail before minting a token")
	}
	rec := post("cafe")
	var got liveTokenResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || !strings.Contains(got.SystemInstruction, "order one drink") || strings.Contains(got.SystemInstruction, domain.Japanese.TutorFor("zh-TW").LiveCoach) {
		t.Fatalf("unexpected mission grant: %s", rec.Body.String())
	}
}

// japaneseCoach is the Live coach's instruction for a Japanese learner.
func japaneseCoach(d practice.Digest, locale string) string {
	return liveCoachInstruction(domain.Japanese.TutorFor(locale).LiveCoach, d, locale)
}
