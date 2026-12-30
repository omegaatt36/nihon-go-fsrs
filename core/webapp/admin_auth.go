package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

// ParseAdminUserID reads the account that may open the admin page, and whether there is one.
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

	slog.WarnContext(r.Context(), "denied admin access", "reason", "no valid session", "path", r.URL.Path)
	renderError(w, r, http.StatusForbidden, "unauthorized")
	return 0, false
}
