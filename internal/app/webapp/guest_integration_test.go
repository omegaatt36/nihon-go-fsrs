package webapp

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/japanese"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/repository/sqlite"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

// devMode=false so requireAuth's real cookie arms fire. Returns the store so
// tests can verify rows persisted under a specific userID.
func newGuestTestHandlerWithDB(t *testing.T, guestEnabled bool) (*Handler, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	quiz := practice.NewQuiz(domain.All)
	scheduler := practice.NewScheduler(store)
	allowlist := NewAllowlist("")
	if !guestEnabled {
		allowlist = NewAllowlist("111")
	}
	h, err := newJapaneseHandler(practice.Quizzes{Kana: quiz}, Params{Scheduler: scheduler, Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo())})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	return h, store
}

// A real botToken exercises the initData-HMAC arm; an admitting allowlist lets
// the Telegram arm reach cookie issuance instead of bouncing at the gate.
func newTelegramTestHandlerWithDB(t *testing.T, botToken string, allowlist *Allowlist) (*Handler, *sqlite.Store) {
	t.Helper()
	store, err := sqlite.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("sqlite.Open(:memory:) failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	quiz := practice.NewQuiz(domain.All)
	scheduler := practice.NewScheduler(store)
	h, err := newJapaneseHandler(practice.Quizzes{Kana: quiz}, Params{Scheduler: scheduler, BotToken: botToken, Allowlist: allowlist, Sessions: NewSessionStore(newMemorySessionRepo())})
	if err != nil {
		t.Fatalf("newHandler: %v", err)
	}
	t.Cleanup(func() {
		if h.sessions != nil {
			h.sessions.Close()
		}
	})
	return h, store
}

// Signs init_data exactly the way ValidateTelegramInitData verifies it, so
// this fixture tracks any change to that algorithm.
func makeInitData(t *testing.T, botToken string, userID int64, username string, authDate time.Time) string {
	t.Helper()
	userJSON, err := json.Marshal(map[string]any{
		"id":         userID,
		"first_name": "Test",
		"username":   username,
	})
	if err != nil {
		t.Fatalf("marshal user JSON: %v", err)
	}
	values := url.Values{}
	values.Set("user", string(userJSON))
	values.Set("auth_date", strconv.FormatInt(authDate.Unix(), 10))
	values.Set("query_id", "test-query-id")
	values.Set("hash", "")

	keys := make([]string, 0, len(values))
	for k := range values {
		if k == "hash" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%s", k, values.Get(k)))
	}
	dataCheckString := strings.Join(parts, "\n")

	secretHMAC := hmac.New(sha256.New, []byte("WebAppData"))
	secretHMAC.Write([]byte(botToken))
	secretKey := secretHMAC.Sum(nil)

	expectedHMAC := hmac.New(sha256.New, secretKey)
	expectedHMAC.Write([]byte(dataCheckString))
	values.Set("hash", hex.EncodeToString(expectedHMAC.Sum(nil)))
	return values.Encode()
}

// One guest cookie must carry mint, protected access, a progress row persisted
// under the negative userID, and visible stats, through existing code paths.
func TestGuestRoundTripPersistsProgressUnderNegativeUserID(t *testing.T) {
	h, store := newGuestTestHandlerWithDB(t, true)

	authRec := httptest.NewRecorder()
	authReq := httptest.NewRequest(http.MethodPost, "/ui/api/auth?guest=true", nil)
	h.handleAuth(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("handleAuth status = %d, want 200 (the guest mint admits the caller), body: %s", authRec.Code, authRec.Body.String())
	}
	var authResp AuthResponse
	if err := json.Unmarshal(authRec.Body.Bytes(), &authResp); err != nil {
		t.Fatalf("decode AuthResponse: %v, body: %s", err, authRec.Body.String())
	}
	if !authResp.Authorized || authResp.Nickname != "guest" {
		t.Fatalf("AuthResponse = %+v, want {Authorized:true, Nickname:\"guest\"}", authResp)
	}
	var sessionCookie *http.Cookie
	for _, c := range authRec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("no %q Set-Cookie in guest auth response: %v", sessionCookieName, authRec.Result().Header.Values("Set-Cookie"))
	}

	guestUserID, ok := h.sessions.Get(t.Context(), sessionCookie.Value)
	if !ok {
		t.Fatalf("sessions.Get(%q) = not-found; guest session was not persisted in the SessionStore", sessionCookie.Value)
	}
	if guestUserID >= 0 {
		t.Fatalf("minted guest userID = %d, want a negative value in [-2147483648, -1]", guestUserID)
	}
	if guestUserID < -2147483648 || guestUserID > -1 {
		t.Fatalf("minted guest userID = %d, want within [-2147483648, -1]", guestUserID)
	}

	quizRec := httptest.NewRecorder()
	quizReq := httptest.NewRequest(http.MethodGet, "/ui/quiz?mode=hiragana&direction=forward&set=seion", nil)
	quizReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionCookie.Value})
	h.handleQuiz(quizRec, quizReq)
	if quizRec.Code != http.StatusOK {
		t.Fatalf("follow-up handleQuiz status = %d, want 200 (the guest cookie admits the protected endpoint), body: %s", quizRec.Code, quizRec.Body.String())
	}
	q := decodeEnvelope[japanese.KanaQuizView](t, quizRec).Data
	hiragana := q.Hiragana
	form := url.Values{"kind": {"kana"}, "mode": {"hiragana"}, "direction": {"forward"}, "set": {"seion"}, "key": {hiragana}, "picked": {q.Answer}, "input": {"choice"}}
	answerReq := httptest.NewRequest(http.MethodPost, "/ui/answer", strings.NewReader(form.Encode()))
	answerReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	answerReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionCookie.Value})
	answerRec := httptest.NewRecorder()
	h.handleAnswer(answerRec, answerReq)
	if answerRec.Code != http.StatusOK {
		t.Fatalf("handleAnswer status = %d, want 200 (the progress row is recorded without error), body: %s", answerRec.Code, answerRec.Body.String())
	}

	persisted, gotRow, err := store.Get(context.Background(), guestUserID, domain.ItemKana, "forward", hiragana)
	if err != nil {
		t.Fatalf("store.Get(guest=%d, ItemKana, forward, %q): %v", guestUserID, hiragana, err)
	}
	if !gotRow {
		t.Fatalf("store.Get(guest=%d, ItemKana, forward, %q) = not-found; answer was not persisted under the guest userID", guestUserID, hiragana)
	}
	if persisted.UserID != guestUserID {
		t.Errorf("persisted row UserID = %d, want %d (a guest row carries the guest's negative userID, never a positive Telegram id)", persisted.UserID, guestUserID)
	}
	if persisted.Correct < 1 {
		t.Errorf("persisted row Correct = %d, want >= 1 (a correct answer increments Correct)", persisted.Correct)
	}

	statsRec := httptest.NewRecorder()
	statsReq := httptest.NewRequest(http.MethodGet, "/ui/stats", nil)
	statsReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionCookie.Value})
	h.handleStats(statsRec, statsReq)
	if statsRec.Code != http.StatusOK {
		t.Fatalf("handleStats status = %d, want 200 (guest cookie reaches /ui/stats), body: %s", statsRec.Code, statsRec.Body.String())
	}
	// A just-answered item has full recall, so it counts in the top band.
	stats := decodeEnvelope[statsView](t, statsRec).Data
	i := slices.IndexFunc(stats.Sections, func(s statsSectionView) bool { return s.Title == "五十音" })
	if i < 0 || stats.Sections[i].Bands[len(stats.Sections[i].Bands)-1].Count == 0 {
		t.Errorf("stats did not reflect the persisted progress in the top band: %+v", stats.Sections)
	}
}

// A valid signed init_data must take the Telegram arm and mint a strictly
// positive userID session, the mirror proof of the guest round-trip above.
func TestTelegramAuthRoundTripPersistsPositiveUserID(t *testing.T) {
	const botToken = "test-bot-token"
	const telegramUserID int64 = 12345
	h, _ := newTelegramTestHandlerWithDB(t, botToken, NewAllowlist("12345"))

	initData := makeInitData(t, botToken, telegramUserID, "alice", time.Now())

	authRec := httptest.NewRecorder()
	authReq := httptest.NewRequest(http.MethodPost, "/ui/api/auth", nil)
	authReq.Header.Set(initDataHeader, initData)
	h.handleAuth(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("handleAuth status = %d, want 200 (the Telegram arm authorizes a valid initData), body: %s", authRec.Code, authRec.Body.String())
	}
	var authResp AuthResponse
	if err := json.Unmarshal(authRec.Body.Bytes(), &authResp); err != nil {
		t.Fatalf("decode AuthResponse: %v, body: %s", err, authRec.Body.String())
	}
	if !authResp.Authorized {
		t.Fatalf("AuthResponse.Authorized = false, want true (valid init_data must authorize), body: %s", authRec.Body.String())
	}
	if authResp.Nickname != "alice" {
		t.Fatalf("AuthResponse.Nickname = %q, want \"alice\" (the embedded Telegram username, preferred over first_name)", authResp.Nickname)
	}

	var sessionCookie *http.Cookie
	for _, c := range authRec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
			break
		}
	}
	if sessionCookie == nil {
		t.Fatalf("no %q Set-Cookie in Telegram auth response: %v", sessionCookieName, authRec.Result().Header.Values("Set-Cookie"))
	}
	gotUserID, ok := h.sessions.Get(t.Context(), sessionCookie.Value)
	if !ok {
		t.Fatalf("sessions.Get(%q) = not-found; Telegram session was not persisted", sessionCookie.Value)
	}
	if gotUserID != telegramUserID {
		t.Fatalf("Telegram session userID = %d, want %d (a Telegram user_id is positive, never confused with a guest row)", gotUserID, telegramUserID)
	}
	if gotUserID <= 0 {
		t.Fatalf("Telegram session userID = %d, want strictly positive", gotUserID)
	}

	quizRec := httptest.NewRecorder()
	quizReq := httptest.NewRequest(http.MethodGet, "/ui/quiz?mode=hiragana&direction=forward&set=seion", nil)
	quizReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionCookie.Value})
	h.handleQuiz(quizRec, quizReq)
	if quizRec.Code != http.StatusOK {
		t.Fatalf("follow-up handleQuiz status = %d, want 200 (a positive Telegram userID is admitted via the allowlist branch), body: %s", quizRec.Code, quizRec.Body.String())
	}
}
