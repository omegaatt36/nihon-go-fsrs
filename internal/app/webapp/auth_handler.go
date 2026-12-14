package webapp

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	initDataMaxAge = 24 * time.Hour
	sessionMaxAge  = 24 * time.Hour
	// guestSessionMaxAge matches on both the server-side entry and the cookie,
	// so a tampered client cannot tell them apart by headers alone.
	guestSessionMaxAge = 7 * 24 * time.Hour
	sessionCookieName  = "nihongo_session"
)

// initDataHeader carries Telegram's signed initData. A header keeps the
// credential out of URLs, so proxy access logs and history never record it.
const initDataHeader = "X-Telegram-Init-Data"

// Guest sessions are free to mint, so each client may only open a few an hour.
const (
	guestMintsPerWindow = 5
	guestMintWindow     = time.Hour
	guestLimiterKeys    = 10000
)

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

	telegramData, err := ValidateTelegramInitData(initData, h.botToken, initDataMaxAge)
	if err != nil {
		renderError(w, r, credentialStatus, "invalid authentication")
		return 0, false
	}

	if !h.allowlist.IsAuthorized(telegramData.UserID) {
		renderError(w, r, http.StatusForbidden, "unauthorized")
		return 0, false
	}
	return telegramData.UserID, true
}

// sessionUserID resolves the session cookie to a user still permitted by the
// allowlist; guest IDs (negative) are only valid while access is unrestricted.
func (h *Handler) sessionUserID(r *http.Request) (int64, bool) {
	sid := readSessionCookie(r)
	if sid == "" {
		return 0, false
	}
	userID, ok := h.sessions.Get(r.Context(), sid)
	if !ok {
		return 0, false
	}
	if userID < 0 {
		return userID, h.allowlist.Unrestricted()
	}
	return userID, h.allowlist.IsAuthorized(userID)
}

func readSessionCookie(r *http.Request) string {
	if c, err := r.Cookie(sessionCookieName); err == nil {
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
		if h.allowlist.Unrestricted() && r.URL.Query().Get("guest") == "true" {
			if !h.guestLimit.allow(clientKey(r, h.trustForwardedFor), time.Now()) {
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
			if err := h.issueGuestSessionCookie(w, r, userID); err != nil {
				slog.Error("failed to issue guest session cookie", "error", err)
				renderError(w, r, http.StatusInternalServerError, "failed to issue session")
				return
			}
			writeAuthJSON(w, AuthResponse{Authorized: true, Nickname: "guest"})
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		writeAuthJSON(w, AuthResponse{Authorized: false, Error: "missing init_data"})
		return
	}

	initData := r.Header.Get(initDataHeader)
	telegramData, err := ValidateTelegramInitData(initData, h.botToken, initDataMaxAge)
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Authorized: false, Error: "invalid authentication"})
		return
	}

	if !h.allowlist.IsAuthorized(telegramData.UserID) {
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

	if err := h.issueSessionCookie(w, r, telegramData.UserID); err != nil {
		slog.Error("failed to issue session cookie", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to issue session")
		return
	}

	writeAuthJSON(w, AuthResponse{Authorized: true, Nickname: nickname})
}

func writeAuthJSON(w http.ResponseWriter, resp AuthResponse) {
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		slog.Warn("failed to encode auth response", "error", err)
	}
}

func (h *Handler) issueSessionCookie(w http.ResponseWriter, r *http.Request, userID int64) error {
	sid, err := h.sessions.NewID()
	if err != nil {
		return err
	}
	if err := h.sessions.Put(r.Context(), sid, userID); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		Secure:   !h.devMode,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(sessionMaxAge.Seconds()),
	})
	return nil
}

// Cookie flags match issueSessionCookie exactly; the longer MaxAge is the intended difference.
func (h *Handler) issueGuestSessionCookie(w http.ResponseWriter, r *http.Request, userID int64) error {
	sid, err := h.sessions.NewID()
	if err != nil {
		return err
	}
	if err := h.sessions.PutWithTTL(r.Context(), sid, userID, guestSessionMaxAge); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		Secure:   !h.devMode,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(guestSessionMaxAge.Seconds()),
	})
	return nil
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
	userID, ok := h.otp.Consume(strings.TrimSpace(req.Code))
	if !ok || !h.allowlist.IsAuthorized(userID) {
		w.WriteHeader(http.StatusForbidden)
		writeAuthJSON(w, AuthResponse{Error: "invalid authentication"})
		return
	}
	if err := h.issueSessionCookie(w, r, userID); err != nil {
		slog.Error("failed to issue session cookie", "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		writeAuthJSON(w, AuthResponse{Error: "failed to issue session"})
		return
	}
	writeAuthJSON(w, AuthResponse{Authorized: true, Nickname: strconv.FormatInt(userID, 10)})
}
