package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// ParseAdminUserID converts the raw flag/env value into an admin account.
// Empty, malformed, zero, and negative values disable the admin feature entirely.
func ParseAdminUserID(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, false
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// requireAdmin authorizes the request against the configured admin account.
// It writes a 403 response and returns false when denied. A zero adminID means
// the admin feature is off: every request is denied regardless of identity.
func (h *Handler) requireAdmin(w http.ResponseWriter, r *http.Request) (int64, bool) {
	if h.adminID == 0 {
		renderError(w, r, http.StatusForbidden, "admin feature is not enabled")
		return 0, false
	}

	sid := h.readSessionCookie(r)
	if sid != "" {
		userID, ok := h.sessions.Get(r.Context(), sid)
		if ok && userID > 0 {
			if userID == h.adminID {
				return userID, true
			}
			slog.WarnContext(r.Context(), "denied admin access", "reason", "session user mismatch", "user_id", userID, "path", r.URL.Path)
			h.proxies.logSecurity(r, eventAdminDenied, reasonNotAdmin)
			renderError(w, r, http.StatusForbidden, "unauthorized")
			return 0, false
		}
	}

	// The Mini App WebView does not always replay the session cookie, so
	// accept freshly signed initData under the same rules as requireAuth.
	if initData := r.Header.Get(initDataHeader); initData != "" {
		telegramData, err := ValidateTelegramInitData(initData, h.botToken, initDataMaxAge)
		if err == nil && telegramData.UserID == h.adminID {
			return telegramData.UserID, true
		}
	}

	slog.WarnContext(r.Context(), "denied admin access", "reason", "no valid session or init_data", "path", r.URL.Path)
	renderError(w, r, http.StatusForbidden, "unauthorized")
	return 0, false
}
