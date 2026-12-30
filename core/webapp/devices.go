package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type devicesView struct {
	Devices    []deviceView
	NewCode    string
	CanAdd     bool
	Provider   string
	Identities []identityView
	Notice     string
	Error      string
	Guest      bool
	status     int
}

type identityView struct {
	ID    int64
	Label string
}

type deviceView struct {
	ID         string
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time
	Current    bool
}

func (h *Handler) handleDevices(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	view := devicesView{}
	if text, failed := h.linkOutcome(r); failed {
		view.Error = text
	} else {
		view.Notice = text
	}
	h.renderDevices(w, r, userID, view)
}

func (h *Handler) handleDevicesSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	view := devicesView{}
	switch r.Form.Get("action") {
	case "add":
		if !h.canAddDevice(userID) {
			renderError(w, r, http.StatusForbidden, "unauthorized")
			return
		}
		code, err := h.otp.Issue(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to issue sign-in code", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not create a sign-in code. Please try again.", "無法產生登入碼，請再試一次。"), http.StatusInternalServerError
			break
		}
		view.NewCode = code
	case "revoke":
		revoked, err := h.sessions.Revoke(r.Context(), userID, r.Form.Get("id"))
		switch {
		case err != nil:
			slog.ErrorContext(r.Context(), "failed to sign out a device", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not sign the device out. Please try again.", "無法登出這台裝置，請再試一次。"), http.StatusInternalServerError
		case !revoked:
			view.Error, view.status = localeText(r, "That device is already signed out.", "這台裝置已經登出了。"), http.StatusNotFound
		default:
			slog.InfoContext(r.Context(), "device signed out", "user_id", userID, "session_id", r.Form.Get("id"))
		}
	case "revoke_others":
		if err := h.sessions.RevokeOthers(r.Context(), userID, h.currentSessionID(r)); err != nil {
			slog.ErrorContext(r.Context(), "failed to sign out other devices", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not sign the other devices out. Please try again.", "無法登出其他裝置，請再試一次。"), http.StatusInternalServerError
		} else {
			slog.InfoContext(r.Context(), "other devices signed out", "user_id", userID)
		}
	case "unlink":
		if h.identities == nil {
			renderError(w, r, http.StatusBadRequest, "unknown action")
			return
		}
		id, err := strconv.ParseInt(r.Form.Get("id"), 10, 64)
		if err != nil {
			renderError(w, r, http.StatusBadRequest, "invalid form")
			return
		}
		if _, err := h.identities.UnlinkIdentity(r.Context(), userID, id); err != nil {
			slog.ErrorContext(r.Context(), "failed to unlink external identity", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not remove the link. Please try again.", "無法解除連結，請再試一次。"), http.StatusInternalServerError
		}
	default:
		renderError(w, r, http.StatusBadRequest, "unknown action")
		return
	}
	h.renderDevices(w, r, userID, view)
}

func (h *Handler) renderDevices(w http.ResponseWriter, r *http.Request, userID int64, view devicesView) {
	view.Guest = userID < 0
	view.CanAdd = h.canAddDevice(userID)
	sessions, err := h.sessions.List(r.Context(), userID)
	if err != nil {
		slog.ErrorContext(r.Context(), "failed to list sessions", "user_id", userID, "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if h.identities != nil && !view.Guest {
		view.Provider = h.externalSignInName()
		linked, err := h.identities.UserIdentities(r.Context(), userID)
		if err != nil {
			slog.ErrorContext(r.Context(), "failed to list external identities", "user_id", userID, "error", err)
			renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
			return
		}
		for _, id := range linked {
			view.Identities = append(view.Identities, identityView{ID: id.ID, Label: id.Label})
		}
	}
	current := h.currentSessionID(r)
	for _, s := range sessions {
		view.Devices = append(view.Devices, deviceView{ID: s.ID, Name: s.Name, CreatedAt: s.CreatedAt, LastUsedAt: s.LastUsedAt, Current: s.ID == current})
	}
	if err := h.render(w, r, "devices", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render devices page", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

func (h *Handler) canAddDevice(userID int64) bool {
	return h.usesCodes() && userID >= 0
}

func (h *Handler) usesCodes() bool {
	localOnly := h.localUserID > 0 && h.listedAccounts <= 1 && !h.devMode && !h.botSignIn
	return h.otp != nil && !localOnly
}

func (h *Handler) currentSessionID(r *http.Request) string {
	session, _ := h.sessions.Session(r.Context(), h.readSessionCookie(r))
	return session.ID
}

func deviceName(userAgent string) string {
	var parts []string
	for _, tokens := range [][][2]string{
		{{"EdgiOS/", "Edge"}, {"EdgA/", "Edge"}, {"Edg/", "Edge"}, {"SamsungBrowser/", "Samsung Internet"}, {"OPR/", "Opera"}, {"FxiOS/", "Firefox"}, {"Firefox/", "Firefox"}, {"CriOS/", "Chrome"}, {"Chrome/", "Chrome"}, {"Safari/", "Safari"}},
		{{"iPhone", "iPhone"}, {"iPad", "iPad"}, {"Android", "Android"}, {"CrOS", "ChromeOS"}, {"Windows", "Windows"}, {"Macintosh", "Mac"}, {"Linux", "Linux"}},
	} {
		for _, token := range tokens {
			if strings.Contains(userAgent, token[0]) {
				parts = append(parts, token[1])
				break
			}
		}
	}
	return strings.Join(parts, " · ")
}
