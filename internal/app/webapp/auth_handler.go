package webapp

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/ratelimit"
)

const (
	initDataMaxAge    = 24 * time.Hour
	sessionCookieName = "nihongo_session"
	// guestSessionMaxAge is also when a guest's progress is purged.
	guestSessionMaxAge = 7 * 24 * time.Hour
)

var (
	// deviceSession keeps a browser or installed app signed in for as long as
	// it is opened now and then. The learner can end it from another device.
	deviceSession = sessionTerms{length: 90 * 24 * time.Hour, renews: true}
	// telegramSession stays short, because Telegram signs the learner in again
	// every time it opens the Mini App.
	telegramSession = sessionTerms{length: 24 * time.Hour}
	guestSession    = sessionTerms{length: guestSessionMaxAge}
)

// timezoneHeader carries the browser's IANA zone at sign-in, so a learner
// starts with their own day boundary instead of the server's.
const timezoneHeader = "X-Nihongo-Timezone"

// initDataHeader carries Telegram's signed initData. A header keeps the
// credential out of URLs, so proxy access logs and history never record it.
const initDataHeader = "X-Telegram-Init-Data"

// Guest sessions are free to mint, so each client may only open a few an hour.
const (
	guestMintsPerWindow = 5
	guestMintWindow     = time.Hour
	guestLimiterKeys    = 10000
)

// A code cannot be guessed within its five minutes even without a limit; this
// only keeps a script from hammering the database.
const (
	codeTriesPerWindow = 30
	codeTryWindow      = time.Minute
)

// admit counts a request against the caller's limit.
func (h *Handler) admit(r *http.Request, limit *ratelimit.Limiter, reason string) bool {
	if limit.Allow(h.proxies.limiterKey(r), time.Now()) {
		return true
	}
	h.proxies.logSecurity(r, eventRateLimited, reason)
	return false
}

func (h *Handler) requireAuth(w http.ResponseWriter, r *http.Request) (int64, bool) {
	userID, hasSession := h.sessionUserID(r)
	if hasSession {
		return userID, true
	}

	credentialStatus := http.StatusUnauthorized
	initData := r.Header.Get(initDataHeader)
	if initData == "" {
		if userID != 0 {
			renderError(w, r, http.StatusForbidden, "unauthorized")
			return 0, false
		}
		renderError(w, r, credentialStatus, "missing init_data")
		return 0, false
	}

	telegramData, err := h.verifyInitData(r, initData)
	if err != nil {
		renderError(w, r, credentialStatus, "invalid authentication")
		return 0, false
	}

	if !h.access.Allowed(r.Context(), telegramData.UserID) {
		renderError(w, r, http.StatusForbidden, "unauthorized")
		return 0, false
	}
	return telegramData.UserID, true
}

// verifyInitData checks what Telegram signed. A forgery is worth a line in the
// security log; a Mini App left open for a day is not.
func (h *Handler) verifyInitData(r *http.Request, initData string) (*TelegramInitData, error) {
	data, err := ValidateTelegramInitData(initData, h.botToken, initDataMaxAge)
	if err != nil && !errors.Is(err, ErrExpiredInitData) {
		h.proxies.logSecurity(r, eventSignInFailed, reasonTelegram)
	}
	return data, err
}

// sessionUserID resolves the session cookie to a user who may still use the
// server; guest IDs (negative) are only valid while access is unrestricted.
func (h *Handler) sessionUserID(r *http.Request) (int64, bool) {
	sid := h.readSessionCookie(r)
	if sid == "" {
		return 0, false
	}
	userID, ok := h.sessions.Get(r.Context(), sid)
	if !ok {
		return 0, false
	}
	return userID, h.access.Allowed(r.Context(), userID)
}

func (h *Handler) readSessionCookie(r *http.Request) string {
	if c, err := r.Cookie(h.cookieName); err == nil {
		return c.Value
	}
	return ""
}

// AuthResponse is the JSON returned by /ui/api/auth.
type AuthResponse struct {
	Authorized bool   `json:"authorized"`
	Nickname   string `json:"nickname,omitempty"`
	Error      string `json:"error,omitempty"`
}

func (h *Handler) handleAuth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")

	if initData := r.Header.Get(initDataHeader); initData == "" {
		if h.localUserID > 0 && r.URL.Query().Get("local") == "true" {
			h.signIn(w, r, h.localUserID, "local", deviceName(r.UserAgent()), deviceSession)
			return
		}
		if h.access.Unrestricted() && r.URL.Query().Get("guest") == "true" {
			if !h.admit(r, h.guestLimit, reasonGuest) {
				w.WriteHeader(http.StatusTooManyRequests)
				writeAuthJSON(w, AuthResponse{Error: "too many guest sessions, try again later"})
				return
			}
			userID, err := GuestMintUserID()
			if err != nil {
				slog.Error("failed to mint guest userID", "error", err)
				renderError(w, r, http.StatusInternalServerError, "failed to issue session")
				return
			}
			h.signIn(w, r, userID, "guest", deviceName(r.UserAgent()), guestSession)
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		writeAuthJSON(w, AuthResponse{Authorized: false, Error: "missing init_data"})
		return
	}

	initData := r.Header.Get(initDataHeader)
	telegramData, err := h.verifyInitData(r, initData)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Authorized: false, Error: "invalid authentication"})
		return
	}

	if !h.access.Allowed(r.Context(), telegramData.UserID) {
		h.proxies.logSecurity(r, eventSignInFailed, reasonNotAllowed)
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Authorized: false, Error: "unauthorized"})
		return
	}

	nickname := telegramData.Username
	if nickname == "" {
		nickname = telegramData.FirstName
	}
	if nickname == "" {
		nickname = strconv.FormatInt(telegramData.UserID, 10)
	}

	h.signIn(w, r, telegramData.UserID, nickname, "Telegram", telegramSession)
}

// signIn starts a session on device for an authenticated user and answers the
// auth request.
func (h *Handler) signIn(w http.ResponseWriter, r *http.Request, userID int64, nickname, device string, terms sessionTerms) {
	err := h.issueSessionCookie(w, r, userID, device, terms)
	if errors.Is(err, errNotAllowed) {
		h.proxies.logSecurity(r, eventSignInFailed, reasonNotAllowed)
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Error: "unauthorized"})
		return
	}
	if err != nil {
		slog.Error("failed to issue session cookie", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to issue session")
		return
	}
	h.adoptDeviceTimezone(r, userID)
	writeAuthJSON(w, AuthResponse{Authorized: true, Nickname: nickname})
}

// adoptDeviceTimezone gives a learner who never saved a daily plan the zone
// their browser reported, keeping the default new-item limit. A saved plan is
// the learner's choice and stays untouched.
func (h *Handler) adoptDeviceTimezone(r *http.Request, userID int64) {
	h.adoptTimezone(r, userID, strings.TrimSpace(r.Header.Get(timezoneHeader)))
}

func (h *Handler) adoptTimezone(r *http.Request, userID int64, zone string) {
	if _, err := domain.ParseTimezone(zone); err != nil {
		return
	}
	if err := h.scheduler.InitializeDailyPlan(r.Context(), userID, zone); err != nil {
		slog.WarnContext(r.Context(), "failed to adopt device timezone", "user_id", userID, "error", err)
	}
}

func writeAuthJSON(w http.ResponseWriter, resp AuthResponse) {
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		slog.Warn("failed to encode auth response", "error", err)
	}
}

var errNotAllowed = errors.New("account may not use this server")

// issueSessionCookie starts a session and ends the one this browser held
// before, which no cookie could reach any more. Every way of signing in ends
// here, so the check covers one that forgets its own.
func (h *Handler) issueSessionCookie(w http.ResponseWriter, r *http.Request, userID int64, device string, terms sessionTerms) error {
	if !h.access.Allowed(r.Context(), userID) {
		return errNotAllowed
	}
	cookie, err := h.sessions.Issue(r.Context(), userID, device, terms)
	if err != nil {
		return err
	}
	if replaced, ok := h.sessions.Session(r.Context(), h.readSessionCookie(r)); ok {
		if _, err := h.sessions.Revoke(r.Context(), replaced.UserID, replaced.ID); err != nil {
			slog.WarnContext(r.Context(), "failed to end the replaced session", "user_id", replaced.UserID, "error", err)
		}
	}
	h.setSessionCookie(w, r, cookie, terms.length)
	return nil
}

// touchSession records that the app was opened on this device, which keeps a
// renewing session and its cookie alive.
func (h *Handler) touchSession(w http.ResponseWriter, r *http.Request) {
	cookie := h.readSessionCookie(r)
	session, ok := h.sessions.Session(r.Context(), cookie)
	if ok && h.sessions.Touch(r.Context(), session) {
		h.setSessionCookie(w, r, cookie, session.IdleLimit)
	}
}

// handleSignOut ends the session of the browser that asks.
func (h *Handler) handleSignOut(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if session, ok := h.sessions.Session(r.Context(), h.readSessionCookie(r)); ok {
		if _, err := h.sessions.Revoke(r.Context(), session.UserID, session.ID); err != nil {
			slog.ErrorContext(r.Context(), "failed to sign out", "user_id", session.UserID, "error", err)
			renderError(w, r, http.StatusInternalServerError, "failed to sign out")
			return
		}
	}
	h.setSessionCookie(w, r, "", -time.Second)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setSessionCookie(w http.ResponseWriter, r *http.Request, sid string, ttl time.Duration) {
	cookie := &http.Cookie{
		Name: h.cookieName, Value: sid, Path: "/",
		HttpOnly: true, Secure: !h.devMode,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(ttl.Seconds()),
	}
	// Telegram Web embeds the app cross-site. Partition its session by
	// top-level site while keeping standalone browser sessions first-party.
	if cookie.Secure && r.Header.Get("X-Nihongo-Embedded") == "1" {
		cookie.SameSite = http.SameSiteNoneMode
		cookie.Partitioned = true
	}
	http.SetCookie(w, cookie)
}

func (h *Handler) handleOTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if h.otp == nil || !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		w.WriteHeader(http.StatusBadRequest)
		writeAuthJSON(w, AuthResponse{Error: "invalid request"})
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		writeAuthJSON(w, AuthResponse{Error: "invalid request"})
		return
	}
	if !h.admit(r, h.codeLimit, reasonCode) {
		w.WriteHeader(http.StatusTooManyRequests)
		writeAuthJSON(w, AuthResponse{Error: "too many attempts, try again later"})
		return
	}
	userID, ok, err := h.otp.Consume(r.Context(), req.Code)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to check sign-in code", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		writeAuthJSON(w, AuthResponse{Error: "failed to check code"})
		return
	}
	if !ok || !h.access.Allowed(r.Context(), userID) {
		h.proxies.logSecurity(r, eventSignInFailed, reasonCode)
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Error: "invalid authentication"})
		return
	}
	if err := h.issueSessionCookie(w, r, userID, deviceName(r.UserAgent()), deviceSession); err != nil {
		slog.Error("failed to issue session cookie", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		writeAuthJSON(w, AuthResponse{Error: "failed to issue session"})
		return
	}
	h.adoptDeviceTimezone(r, userID)
	writeAuthJSON(w, AuthResponse{Authorized: true, Nickname: strconv.FormatInt(userID, 10)})
}
