package webapp

import (
	"log/slog"
	"net/http"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// reminderSettingsView is the settings form state. Time and Timezone are the
// raw strings shown in the inputs: the persisted values on GET, or the user's
// submitted values when a validation error re-renders.
type reminderSettingsView struct {
	Enabled  bool
	Time     string
	Timezone string
	Error    string
	Saved    bool
	status   int
}

// handleReminderSettings GET renders the current settings form; a user with
// no stored row sees the defaults (disabled, 05:30, the server's time zone).
func (h *Handler) handleReminderSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}

	view := reminderSettingsView{}
	if h.reminderSettings != nil {
		settings, err := h.reminderSettings.Get(r.Context(), userID)
		if err != nil {
			slog.WarnContext(r.Context(), "failed to load reminder settings", "user_id", userID, "error", err)
			view.Error = localeText(r, "Could not load settings.", "無法載入設定。")
			view.status = http.StatusInternalServerError
		} else {
			view.Enabled = settings.Enabled
			view.Time = domain.FormatReminderTime(settings.MinuteOfDay)
			view.Timezone = settings.Timezone
		}
	} else {
		defaults := domain.DefaultReminderSettings()
		view.Enabled = defaults.Enabled
		view.Time = domain.FormatReminderTime(defaults.MinuteOfDay)
		view.Timezone = defaults.Timezone
	}
	h.renderReminderSettings(w, r, view)
}

// handleReminderSettingsSave validates the submitted form — an invalid time
// or unknown time zone re-renders with a visible error, keeping the
// submitted values and leaving the persisted row untouched — and persists on
// success with a confirmation.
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

	view := reminderSettingsView{Enabled: enabled, Time: timeRaw, Timezone: timezone}
	minuteOfDay, err := domain.ParseReminderTime(timeRaw)
	if err != nil {
		view.Error = localeText(r, "Time must be formatted as HH:MM (for example 05:30).", "時間格式須為 HH:MM（例如 05:30）。")
		view.status = http.StatusUnprocessableEntity
		h.renderReminderSettings(w, r, view)
		return
	}
	if _, err := domain.ParseTimezone(timezone); err != nil {
		view.Error = localeText(r, "Enter a valid timezone name (for example Asia/Taipei) or tap \"Use device timezone\".", "請輸入有效的時區名稱（例如 Asia/Taipei），或按「使用裝置時區」。")
		view.status = http.StatusUnprocessableEntity
		h.renderReminderSettings(w, r, view)
		return
	}

	settings := domain.ReminderSettings{Enabled: enabled, MinuteOfDay: minuteOfDay, Timezone: timezone}
	if err := h.reminderSettings.Save(r.Context(), userID, settings); err != nil {
		slog.ErrorContext(r.Context(), "failed to save reminder settings", "user_id", userID, "error", err)
		view.Error = localeText(r, "Could not save settings. Please try again.", "無法儲存設定，請再試一次。")
		view.status = http.StatusInternalServerError
		h.renderReminderSettings(w, r, view)
		return
	}
	slog.Info("reminder settings saved", "user_id", userID, "enabled", enabled, "minute_of_day", minuteOfDay, "timezone", timezone)

	view.Saved = true
	view.Time = domain.FormatReminderTime(minuteOfDay)
	h.renderReminderSettings(w, r, view)
}

func (h *Handler) renderReminderSettings(w http.ResponseWriter, r *http.Request, view reminderSettingsView) {
	if err := h.render(w, r, "reminder", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render reminder settings", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}
