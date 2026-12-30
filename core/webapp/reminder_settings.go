package webapp

import (
	"context"
	"encoding/base64"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/learner"
	"github.com/omegaatt36/nihon-go-fsrs/core/push"
	"github.com/omegaatt36/nihon-go-fsrs/core/study"
)

type reminderSettingsView struct {
	Enabled     bool
	Time        string
	Timezone    string
	Error       string
	Saved       bool
	Telegram    bool
	HasTelegram bool
	PushKey     string
	PushOn      bool
	PushDevices int
	Notice      string
	status      int
}

// PushNotifier keeps the browsers that get reminders and sends to them.
type PushNotifier interface {
	PublicKey() string
	Subscribe(ctx context.Context, sub push.Subscription) error
	Unsubscribe(ctx context.Context, sessionID string) error
	Devices(ctx context.Context, userID int64) ([]string, error)
	SendTest(ctx context.Context, userID int64, sessionID, title string) error
}

func (h *Handler) handleReminderSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.reminderSettings == nil {
		renderError(w, r, http.StatusServiceUnavailable, "reminder feature is not enabled")
		return
	}

	h.renderReminderSettings(w, r, userID, h.storedReminderSettings(r, userID))
}

func (h *Handler) storedReminderSettings(r *http.Request, userID int64) reminderSettingsView {
	view := reminderSettingsView{}
	settings, err := h.reminderSettings.Get(r.Context(), userID)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load reminder settings", "user_id", userID, "error", err)
		view.Error = localeText(r, "Could not load settings.", "無法載入設定。")
		view.status = http.StatusInternalServerError
	} else {
		view.Enabled = settings.Enabled
		view.Time = learner.FormatReminderTime(settings.MinuteOfDay)
		view.Timezone = settings.Timezone
		view.Telegram = settings.Telegram
	}
	return view
}

func (h *Handler) handleReminderPush(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.reminderSettings == nil || h.push == nil {
		renderError(w, r, http.StatusServiceUnavailable, "reminder feature is not enabled")
		return
	}
	sessionID := h.currentSessionID(r)
	if sessionID == "" {
		renderError(w, r, http.StatusForbidden, "unauthorized")
		return
	}
	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	view := h.storedReminderSettings(r, userID)
	switch r.Form.Get("action") {
	case "subscribe":
		p256dh, keyErr := base64.RawURLEncoding.DecodeString(r.Form.Get("p256dh"))
		auth, authErr := base64.RawURLEncoding.DecodeString(r.Form.Get("auth"))
		if keyErr != nil || authErr != nil {
			renderError(w, r, http.StatusBadRequest, "invalid form")
			return
		}
		sub := push.Subscription{SessionID: sessionID, UserID: userID, Endpoint: r.Form.Get("endpoint"), P256dh: p256dh, Auth: auth}
		if err := h.push.Subscribe(r.Context(), sub); err != nil {
			slog.ErrorContext(r.Context(), "failed to turn on notifications", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not turn on notifications. Please try again.", "無法開啟通知，請再試一次。"), http.StatusInternalServerError
			break
		}
		view.Notice = localeText(r, "Notifications are on for this device.", "這台裝置的通知已開啟。")
	case "unsubscribe":
		if err := h.push.Unsubscribe(r.Context(), sessionID); err != nil {
			slog.ErrorContext(r.Context(), "failed to turn off notifications", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "Could not turn off notifications. Please try again.", "無法關閉通知，請再試一次。"), http.StatusInternalServerError
		}
	case "test":
		if !h.codeLimit.Allow(h.proxies.limiterKey(r), time.Now()) {
			renderError(w, r, http.StatusTooManyRequests, "too many attempts, try again later")
			return
		}
		if err := h.push.SendTest(r.Context(), userID, sessionID, localeText(r, "Notifications work on this device.", "這台裝置收得到通知。")); err != nil {
			slog.WarnContext(r.Context(), "test notification failed", "user_id", userID, "error", err)
			view.Error, view.status = localeText(r, "The test notification could not be sent. Turn notifications off and on again, then retry.", "無法傳送測試通知，請把通知關閉再開啟，然後重試。"), http.StatusBadGateway
			break
		}
		view.Notice = localeText(r, "Test notification sent. It should appear in a moment.", "測試通知已送出，應該馬上就會出現。")
	default:
		renderError(w, r, http.StatusBadRequest, "unknown action")
		return
	}
	h.renderReminderSettings(w, r, userID, view)
}

func (h *Handler) handleReminderSettingsSave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	if h.reminderSettings == nil {
		renderError(w, r, http.StatusServiceUnavailable, "reminder feature is not enabled")
		return
	}

	if err := r.ParseForm(); err != nil {
		renderError(w, r, http.StatusBadRequest, "invalid form")
		return
	}
	enabled := r.Form.Get("enabled") == "on"
	timeRaw := r.Form.Get("time")
	timezone := r.Form.Get("timezone")
	telegram := r.Form.Get("telegram") == "on"
	if !h.botSignIn {
		telegram = h.storedReminderSettings(r, userID).Telegram
	}

	view := reminderSettingsView{Enabled: enabled, Time: timeRaw, Timezone: timezone, Telegram: telegram}
	minuteOfDay, err := learner.ParseReminderTime(timeRaw)
	if err != nil {
		view.Error = localeText(r, "Time must be formatted as HH:MM (for example 05:30).", "時間格式須為 HH:MM（例如 05:30）。")
		view.status = http.StatusUnprocessableEntity
		h.renderReminderSettings(w, r, userID, view)
		return
	}
	if _, err := study.ParseTimezone(timezone); err != nil {
		view.Error = localeText(r, "Enter a valid timezone name (for example Asia/Taipei) or tap \"Use device timezone\".", "請輸入有效的時區名稱（例如 Asia/Taipei），或按「使用裝置時區」。")
		view.status = http.StatusUnprocessableEntity
		h.renderReminderSettings(w, r, userID, view)
		return
	}

	settings := learner.ReminderSettings{Enabled: enabled, MinuteOfDay: minuteOfDay, Timezone: timezone, Telegram: telegram}
	if err := h.reminderSettings.Save(r.Context(), userID, settings); err != nil {
		slog.ErrorContext(r.Context(), "failed to save reminder settings", "user_id", userID, "error", err)
		view.Error = localeText(r, "Could not save settings. Please try again.", "無法儲存設定，請再試一次。")
		view.status = http.StatusInternalServerError
		h.renderReminderSettings(w, r, userID, view)
		return
	}
	slog.Info("reminder settings saved", "user_id", userID, "enabled", enabled, "minute_of_day", minuteOfDay, "timezone", timezone)

	view.Saved = true
	view.Time = learner.FormatReminderTime(minuteOfDay)
	h.renderReminderSettings(w, r, userID, view)
}

func (h *Handler) renderReminderSettings(w http.ResponseWriter, r *http.Request, userID int64, view reminderSettingsView) {
	view.HasTelegram = h.botSignIn
	if h.push != nil {
		view.PushKey = h.push.PublicKey()
		devices, err := h.push.Devices(r.Context(), userID)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to list notified devices", "user_id", userID, "error", err)
		}
		view.PushDevices = len(devices)
		view.PushOn = slices.Contains(devices, h.currentSessionID(r))
	}
	if err := h.render(w, r, "reminder", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reminder settings", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
